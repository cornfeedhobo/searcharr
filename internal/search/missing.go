package search

import (
	"context"
	"errors"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"math/rand/v2"
	"slices"
	"sort"
	"time"
)

var errSource = errors.New("incomplete source")

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02"} {
		if v, e := time.Parse(layout, s); e == nil {
			return v
		}
	}
	return time.Time{}
}
func available(o arr.Object) bool {
	return o["isAvailable"] != false || o.String("digitalRelease") == "" && o.String("physicalRelease") == "" && o.String("inCinemas") == ""
}
func released(o arr.Object) time.Time {
	d, p := parseTime(o.String("digitalRelease")), parseTime(o.String("physicalRelease"))
	if d.IsZero() || !p.IsZero() && p.Before(d) {
		d = p
	}
	if d.IsZero() {
		d = parseTime(o.String("inCinemas"))
	}
	return d
}
func dense(rows []arr.Object, now time.Time, series bool) bool {
	n, missing := 0, 0
	for _, r := range rows {
		air := parseTime(r.String("airDateUtc"))
		if series && r.Int("seasonNumber") == 0 || !r.Bool("monitored") || air.IsZero() || air.After(now) {
			continue
		}
		n++
		if !r.Bool("hasFile") {
			missing++
		}
	}
	return n > 0 && 2*missing >= n
}
func (s *selection) pages(ctx context.Context, cutoff bool) ([]arr.Object, error) {
	path := "/wanted/missing"
	if cutoff {
		path = "/wanted/cutoff"
	}
	random := cutoff || s.inst.String("search_order") == "random"
	size, budget := 1000, 1000
	fetch := func(page, size int) (arr.Object, error) {
		path := fmt.Sprintf("%s?monitored=true&page=%d&pageSize=%d", path, page, size)
		if s.inst.String("type") == "sonarr" {
			path += "&includeSeries=true"
		}
		return s.inst.Client.Get(ctx, path, time.Minute)
	}
	var order []int
	if random {
		size = min(250, max(50, s.limit*10))
		budget = max(10, (4*s.limit+size-1)/size)
		if cutoff {
			size = max(50, s.limit*5)
			budget = 20
		}
		v, e := fetch(1, 1)
		if e != nil || v["totalRecords"] == nil {
			return nil, errSource
		}
		total := v.Int("totalRecords")
		if total < 0 || total > 1000000000 {
			return nil, errSource
		}
		count := (int(total) + size - 1) / size
		// Sample a prefix of a shuffled range without allocating a page per remote record.
		swaps := map[int]int{}
		for j := 0; j < min(count, budget); j++ {
			k := j + rand.IntN(count-j)
			x, ok := swaps[k]
			if !ok {
				x = k
			}
			y, ok := swaps[j]
			if !ok {
				y = j
			}
			swaps[k] = y
			order = append(order, x+1)
		}
	}
	var out []arr.Object
	for n := 0; n < budget; n++ {
		page := n + 1
		if random {
			if n >= len(order) {
				break
			}
			page = order[n]
		}
		v, e := fetch(page, size)
		records := v.Rows("records")
		if e != nil || records == nil {
			if !random || n == 0 {
				return nil, errSource
			}
			s.warn = "partial page results"
			continue
		}
		if random {
			rand.Shuffle(len(records), func(a, b int) { records[a], records[b] = records[b], records[a] })
		}
		out = append(out, records...)
		if !random {
			if int64(len(out)) >= v.Int("totalRecords") || len(records) == 0 {
				break
			}
			if n+1 == budget {
				return nil, errSource
			}
		}
	}
	return out, nil
}
func (s *selection) target(o arr.Object) Target {
	t := Target{ID: o.Int("id"), Title: o.String("title"), Kind: "movie", Profile: o.Int("qualityProfileId"), Air: released(o)}
	t.Key = "mov:" + arr.ID(t.ID)
	if s.inst.String("type") == "sonarr" {
		series := o.Obj("series")
		t.Kind = "episode"
		t.Series = o.Int("seriesId")
		t.Season = o.Int("seasonNumber")
		t.Profile = series.Int("qualityProfileId")
		t.Anime = series.String("seriesType") == "anime"
		t.Key = "ep:" + arr.ID(t.ID)
		t.Air = parseTime(o.String("airDateUtc"))
		t.Title = fmt.Sprintf("%s S%02dE%02d %s", series.String("title"), t.Season, o.Int("episodeNumber"), t.Title)
	}
	return t
}
func (s *selection) scope(ctx context.Context, t Target) Target {
	mode := s.inst.String("missing_mode")
	if t.Series <= 0 || t.Anime || mode == "episode" || s.inst.String("checked_search") != "off" {
		return t
	}
	path := "/episode?seriesId=" + arr.ID(t.Series)
	if mode == "show_batch" {
		rows, e := s.inst.Client.List(ctx, path)
		if e != nil {
			return t
		}
		if dense(rows, s.now, true) {
			t.Kind = "series"
			t.Key = "ser:" + arr.ID(t.Series)
			return t
		}
	}
	rows, e := s.inst.Client.List(ctx, path+"&season="+arr.ID(t.Season))
	if e == nil && dense(rows, s.now, false) {
		t.Kind = "season"
		t.Key = "sea:" + arr.ID(t.Series) + ":" + arr.ID(t.Season)
	}
	return t
}
func (s *selection) missing(ctx context.Context) ([]Target, error) {
	rows, e := s.pages(ctx, false)
	if e != nil {
		return nil, e
	}
	var candidates []Target
	seen := map[int64]bool{}
	for _, o := range rows {
		t := s.target(o)
		if t.ID <= 0 || seen[t.ID] || o.Bool("hasFile") || o["monitored"] == false || o.Obj("series")["monitored"] == false || t.Kind == "movie" && !available(o) {
			continue
		}
		seen[t.ID] = true
		delay := s.inst.Int("hours_after_release")
		if !s.force && delay > 0 && !t.Air.IsZero() && t.Air.Add(time.Duration(delay)*time.Hour).After(s.now) {
			continue
		}
		if s.eligible(&t, false) {
			candidates = append(candidates, t)
		}
	}
	order := s.inst.String("search_order")
	if order != "random" {
		sort.SliceStable(candidates, func(a, b int) bool {
			if order == "newest_first" {
				return candidates[a].Air.After(candidates[b].Air)
			}
			return candidates[a].Air.Before(candidates[b].Air)
		})
	}
	if order == "smart" {
		candidates = smart(candidates, s.now)
	}
	used := map[string]bool{}
	var out []Target
	for _, t := range candidates {
		group := t.Key
		switch {
		case t.Anime:
			group = "anime"
		case t.Series > 0 && s.inst.String("missing_mode") == "show_batch":
			group = "show:" + arr.ID(t.Series)
		case t.Series > 0 && s.inst.String("missing_mode") != "episode":
			group = seasonKey(t)
		}
		if used[group] {
			continue
		}
		used[group] = true
		t = s.scope(ctx, t)
		out = append(out, t)
		if len(out) == s.limit {
			break
		}
	}
	return out, nil
}
func smart(in []Target, now time.Time) []Target {
	var recent, old, out []Target
	for _, t := range in {
		if t.Air.Before(now.AddDate(0, 0, -30)) {
			old = append(old, t)
		} else {
			recent = append(recent, t)
		}
	}
	for len(recent)+len(old) > 0 {
		for j := range 10 {
			p := &recent
			if j >= 5 {
				p = &old
			}
			if j >= 8 && len(old) == 0 {
				p = &recent
			}
			if len(*p) == 0 {
				continue
			}
			n := 0
			if j < 8 {
				n = rand.IntN(len(*p))
			}
			out = append(out, (*p)[n])
			*p = slices.Delete(*p, n, n+1)
		}
	}
	return out
}
