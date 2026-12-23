package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/checked"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"sync"
	"time"
)

type repair struct {
	mu    sync.Mutex
	items []store.Result
}

func (m *Manager) persist(a *agent, r *store.Result) error {
	a.repair.mu.Lock()
	defer a.repair.mu.Unlock()
	if r != nil {
		a.repair.items = append(a.repair.items, *r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for len(a.repair.items) > 0 {
		if e := m.DB.Record(ctx, a.repair.items[0]); e != nil {
			return e
		}
		a.repair.items = a.repair.items[1:]
	}
	return nil
}
func (m *Manager) log(i store.Instance, skill, level, msg string) {
	m.DB.Log(m.ctx, i.ID(), i.String("name"), level, skill, msg, i.Client.Key)
}
func (m *Manager) run(ctx context.Context, a *agent, i store.Instance, skill string, force bool) {
	if m.persist(a, nil) != nil || !m.DB.Ready(ctx) {
		m.log(i, skill, "error", "storage unavailable or pending recovery")
		return
	}
	// Each run owns its profile snapshot, even when both jobs overlap.
	snapshot, err := m.DB.Instance(ctx, i.ID())
	if err != nil || snapshot.Revision() != i.Revision() {
		return
	}
	snapshot.Client.Current = i.Client.Current
	i = snapshot
	run, e := m.DB.BeginRun(ctx, i, skill, m.Now())
	if e != nil {
		return
	}
	failed := true
	note := "search interrupted"
	handled := false
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if e := m.DB.Finish(end, run, failed, note); e != nil {
			m.log(i, skill, "error", "could not finish run")
			return
		}
		level := "info"
		if failed {
			level = "error"
		}
		if note == "" {
			note = "search finished"
		}
		m.log(i, skill, level, note)
	}()
	limit := int(i.Int("missing_per_run"))
	if skill == upgrades {
		limit = int(i.Int("upgrades_per_run"))
	}
	if limit == 0 {
		failed = false
		note = "zero limit"
		return
	}
	sel := selection{inst: i, now: m.Now(), limit: limit, force: force}
	var runner *checked.Runner
	var deadline time.Time
	settings := i.Obj("checked_search_settings")
	fp := ""
	if i.String("checked_search") != "off" {
		deadline = time.Now().Add(time.Duration(settings.Int("time_budget_minutes")) * time.Minute)
		fp = checked.Fingerprint(i.String("type"), settings)
		runner = &checked.Runner{Client: i.Client, Settings: settings, Sonarr: i.String("type") == "sonarr", Active: i.String("checked_search") == "active", Revision: i.Revision(), Names: &a.names,
			Reserve: func(ctx context.Context) func() {
				undo := a.rate.reserve(ctx, int(i.Int("rate_cap")), time.Duration(i.Int("rate_window_minutes"))*time.Minute, time.Duration(i.Int("seconds_between_actions"))*time.Second)
				if undo != nil && !m.DB.Ready(ctx) {
					undo()
					return nil
				}
				return undo
			}}
		if !runner.Preflight(ctx) {
			failed = false
			note = "paused: indexer flags differ or indexers unreadable"
			return
		}
		if runner.Active {
			var err error
			sel.downloading, err = runner.Queue(ctx, 0)
			if err != nil {
				sel.warn = "bulk queue unavailable, checking individually"
			}
		}
	}
	if e = sel.refresh(ctx, m.DB); e != nil {
		return
	}
	sel.progress, e = m.DB.Progress(ctx, i, m.Now(), fp)
	if e != nil {
		return
	}
	var targets []Target
	if skill == missing {
		targets, e = sel.missing(ctx)
	} else {
		targets, e = sel.upgrades(ctx)
	}
	if e != nil {
		note = "source unavailable"
		return
	}
	if m.DB.Wanted(ctx, run, len(targets)) != nil {
		note = "could not store selection"
		return
	}
	series := map[int64]int64{}
	for _, t := range targets {
		if ctx.Err() != nil || !m.DB.Ready(ctx) {
			failed = !handled
			return
		}
		if t.Profile == 0 && t.Series > 0 {
			profile, seen := series[t.Series]
			if !seen {
				o, _ := i.Client.Get(ctx, "/series/"+arr.ID(t.Series))
				profile = o.Int("qualityProfileId")
				series[t.Series] = profile
			}
			t.Profile = profile
			t.Fingerprint = i.Obj("profile_fingerprints").String(arr.ID(profile))
		}
		var result store.Result
		var ok bool
		if runner == nil {
			result, ok = m.native(ctx, a, i, t, run)
		} else {
			if !time.Now().Before(deadline) {
				sel.warn = "time budget reached"
				break
			}
			var out checked.Result
			out, ok = runner.Check(ctx, t.ID, t.Series)
			if ok {
				result = checkedResult(i, skill, run, t, out, fp, m.Now())
			}
		}
		if !ok {
			if ctx.Err() != nil {
				failed = !handled
				return
			}
			sel.warn = "rate limit reached"
			break
		}
		if e = m.persist(a, &result); e != nil {
			note = "outcome pending storage recovery"
			return
		}
		if result.Status != "failed" {
			handled = true
		}
	}
	failed = false
	note = sel.warn
}
func checkedResult(i store.Instance, skill string, run int64, t Target, out checked.Result, fp string, now time.Time) store.Result {
	d := &store.Decision{Mode: i.String("checked_search"), Skill: skill, Settings: fp, Outcome: out.Outcome, Reason: store.Redact(out.Reason, i.Client.Key), Candidates: out.Candidates, Profile: out.Profile, Round: i.Int("dry_run_round")}
	for _, c := range d.Candidates {
		for _, k := range []string{"title", "indexer", "quality"} {
			c[k] = store.Redact(c.String(k), i.Client.Key)
		}
		if c.Bool("chosen") {
			d.Pick = c
		}
		if c.Bool("arr_choice") {
			d.First = c
		}
	}
	if f := i.Obj("profile_fingerprints").String(arr.ID(out.Profile)); f != "" {
		t.Fingerprint = f
	}
	r := store.Result{Instance: i.ID(), Run: run, Target: t.ID, Title: store.Redact(t.Title, i.Client.Key), Kind: t.Kind, Key: t.Key, Fingerprint: t.Fingerprint, At: now, Decision: d}
	if d.Mode == "dry_run" {
		return r
	}
	switch d.Outcome {
	case "grabbed", "grab_uncertain":
		r.Block = true
		r.Grab = true
		r.Status = "grabbed"
		if d.Outcome == "grab_uncertain" {
			r.Status = "failed"
		}
		if skill == upgrades && t.Series > 0 {
			r.Hold = holdKey(t)
		}
	case "error", "grab_failed":
		r.Status = "failed"
	case "no_results", "no_clean_hit":
		r.Status = "no_hit"
		r.Block = true
		r.Empty = d.Outcome == "no_results"
	}
	return r
}
