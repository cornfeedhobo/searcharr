package checked

import (
	"context"
	"errors"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"sort"
	"strings"
	"sync"
	"time"
)

type contextResult struct {
	rows []arr.Object
	err  error
}
type Names struct {
	mu       sync.Mutex
	revision string
	until    time.Time
	shows    []arr.Object
}
type Runner struct {
	Client         arr.Client
	Settings       arr.Object
	Sonarr, Active bool
	Revision       string
	Names          *Names
	Reserve        func(context.Context) func()
	cache          map[string]contextResult
}
type Result struct {
	Outcome, Reason string
	Candidates      []arr.Object
	Profile         int64
}
type Snapshot struct {
	Media, Parent arr.Object
	Profile, File int64
	Has           bool
}

func (r *Runner) Preflight(ctx context.Context) bool {
	r.cache = map[string]contextResult{}
	rows, e := r.Client.List(ctx, "/indexer")
	if e != nil {
		return false
	}
	for _, v := range rows {
		a, ok := v["enableAutomaticSearch"].(bool)
		b, yes := v["enableInteractiveSearch"].(bool)
		if !ok || !yes || a != b {
			return false
		}
	}
	return true
}
func (r *Runner) Queue(ctx context.Context, id int64) (map[int64]bool, error) {
	k := "movieId"
	if r.Sonarr {
		k = "episodeId"
	}
	path := "/queue/details"
	if id > 0 {
		q := k
		if r.Sonarr {
			q += "s"
		}
		path += "?" + q + "=" + arr.ID(id)
	}
	rows, e := r.Client.List(ctx, path)
	if e != nil {
		return nil, e
	}
	out := map[int64]bool{}
	for _, v := range rows {
		switch v.String("status") {
		case "delay", "downloadClientUnavailable", "fallback":
			continue
		}
		switch v.String("trackedDownloadState") {
		case "failed", "failedPending":
			continue
		}
		if n := v.Int(k); n > 0 {
			out[n] = true
		}
	}
	return out, nil
}
func (r *Runner) load(ctx context.Context, id, series int64) (Snapshot, string, error) {
	var x Snapshot
	kind := "movie"
	if r.Sonarr {
		kind = "episode"
	}
	bad := errors.New("incomplete target")
	o, e := r.Client.Get(ctx, "/"+kind+"/"+arr.ID(id))
	if e != nil || o.Int("id") != id {
		return x, "", bad
	}
	x.Media = o
	x.Parent = o
	if r.Sonarr {
		n := o.Int("seriesId")
		if n <= 0 || series > 0 && series != n {
			return x, "", bad
		}
		x.Parent, e = r.Client.Get(ctx, "/series/"+arr.ID(n))
		if e != nil || x.Parent.Int("id") != n {
			return x, "", bad
		}
	}
	x.Profile = x.Parent.Int("qualityProfileId")
	x.File = o.Int(kind + "FileId")
	if x.File == 0 {
		x.File = o.Obj(kind + "File").Int("id")
	}
	x.Has = o.Bool("hasFile")
	if r.Active {
		m, a := o["monitored"].(bool)
		p, b := x.Parent["monitored"].(bool)
		_, h := o["hasFile"].(bool)
		if !a || !b || !h || x.Profile <= 0 || x.Has != (x.File > 0) {
			return x, "", bad
		}
		if !m {
			return x, kind + " monitoring disabled", nil
		}
		if !p {
			return x, "series monitoring disabled", nil
		}
	}
	return x, "", nil
}
func overlap(a, b any) bool {
	x, ok := a.([]any)
	y, yes := b.([]any)
	if !ok || !yes || len(x) == 0 || len(y) == 0 {
		return true
	}
	for _, v := range x {
		for _, w := range y {
			if v == w {
				return true
			}
		}
	}
	return false
}
func (r *Runner) healthy(ctx context.Context, x Snapshot) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(6 * time.Second):
	}
	rows, e := r.Client.List(ctx, "/health")
	if e != nil {
		return false
	}
	for _, h := range rows {
		if h.String("source") == "" {
			return false
		}
		if h.String("source") != "IndexerStatusCheck" && h.String("source") != "IndexerLongTermStatusCheck" {
			continue
		}
		_, names, ok := strings.Cut(h.String("message"), ":")
		if !ok {
			return false
		}
		indexers, e := r.Client.List(ctx, "/indexer")
		if e != nil {
			return false
		}
		for _, name := range strings.Split(names, ",") {
			found := false
			for _, i := range indexers {
				if i.String("name") == strings.TrimSpace(name) && i.String("name") != "" {
					found = true
					if i["enableInteractiveSearch"] != false && overlap(i["tags"], x.Parent["tags"]) {
						return false
					}
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}
func noResults(rows []arr.Object) string {
	if len(rows) == 0 {
		return "no releases returned"
	}
	counts := map[string]int{}
	for _, v := range rows {
		seen := map[string]bool{}
		for _, reason := range list(v["rejections"]) {
			if !seen[reason] {
				seen[reason] = true
				counts[reason]++
			}
		}
	}
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		if counts[keys[a]] == counts[keys[b]] {
			return keys[a] < keys[b]
		}
		return counts[keys[a]] > counts[keys[b]]
	})
	msg := fmt.Sprintf("%d releases, none approved", len(rows))
	for _, k := range keys[:min(3, len(keys))] {
		msg += fmt.Sprintf(" · %s (%d)", k, counts[k])
	}
	return msg
}
func (r *Runner) Check(ctx context.Context, id, series int64) (res Result, ok bool) {
	res.Outcome = "error"
	res.Reason = "target unavailable"
	x, change, e := r.load(ctx, id, series)
	if e != nil {
		return res, true
	}
	res.Profile = x.Profile
	if change != "" {
		res.Outcome = "changed_meanwhile"
		res.Reason = change
		return res, true
	}
	if r.Active {
		q, e := r.Queue(ctx, id)
		if e != nil {
			res.Reason = "queue unreadable"
			return res, true
		}
		if q[id] {
			res.Outcome = "changed_meanwhile"
			res.Reason = "already downloading"
			return res, true
		}
	}
	release := r.Reserve(ctx)
	if release == nil {
		return res, false
	}
	timeout := time.Duration(r.Settings.Int("release_timeout_seconds")) * time.Second
	param := "movieId"
	if r.Sonarr {
		param = "episodeId"
	}
	rows, e := r.Client.List(ctx, "/release?"+param+"="+arr.ID(id), timeout)
	if e != nil {
		if !arr.Unknown(e) {
			release()
		}
		res.Reason = "release search unavailable"
		return res, ctx.Err() == nil
	}
	pick, bad := r.choose(ctx, x, rows, &res)
	if ctx.Err() != nil {
		return res, false
	}
	if pick == nil {
		if bad || !r.healthy(ctx, x) {
			res.Reason = "parse or indexer verification failed"
			return res, ctx.Err() == nil
		}
		if len(res.Candidates) == 0 {
			res.Outcome = "no_results"
			res.Reason = noResults(rows)
		} else {
			res.Outcome = "no_clean_hit"
			res.Reason = "no passing candidates"
		}
		return res, true
	}
	res.Outcome = "would_grab"
	res.Reason = ""
	if r.Active {
		res.Outcome, res.Reason = r.grab(ctx, x, pick, timeout)
	}
	return res, res.Outcome != ""
}
