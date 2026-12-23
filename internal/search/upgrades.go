package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"math/rand/v2"
	"sort"
	"time"
)

func (s *selection) source(ctx context.Context, cutoff bool) ([]Target, error) {
	sonarr := s.inst.String("type") == "sonarr"
	var rows []arr.Object
	var e error
	if cutoff {
		rows, e = s.pages(ctx, true)
	} else if !sonarr {
		rows, e = s.inst.Client.List(ctx, "/movie?monitored=true")
	} else {
		if !s.fresh {
			return nil, errSource
		}
		series, e := s.inst.Client.List(ctx, "/series", time.Minute)
		if e != nil {
			return nil, e
		}
		rand.Shuffle(len(series), func(a, b int) { series[a], series[b] = series[b], series[a] })
		attempts, failures := 0, 0
		for _, show := range series {
			p := s.profiles[show.Int("qualityProfileId")]
			if !show.Bool("monitored") || show.Obj("statistics").Int("episodeFileCount") == 0 || !p.Bool("upgradeAllowed") || !integer(p["cutoffFormatScore"]) {
				continue
			}
			attempts++
			eps, e := s.inst.Client.List(ctx, "/episode?seriesId="+arr.ID(show.Int("id"))+"&includeEpisodeFile=true")
			if e != nil {
				failures++
				s.warn = "episode lists incomplete"
			} else {
				for _, ep := range eps {
					score := ep.Obj("episodeFile")
					if ep.Bool("monitored") && ep.Bool("hasFile") && integer(score["customFormatScore"]) && score.Int("customFormatScore") < p.Int("cutoffFormatScore") {
						ep["series"] = show
						rows = append(rows, ep)
					}
				}
			}
			if attempts >= 10 || len(rows) >= 20*s.limit {
				break
			}
		}
		if attempts > 0 && failures == attempts {
			return nil, errSource
		}
	}
	if e != nil {
		return nil, e
	}
	if !cutoff {
		rand.Shuffle(len(rows), func(a, b int) { rows[a], rows[b] = rows[b], rows[a] })
		if sonarr {
			sort.SliceStable(rows, func(a, b int) bool {
				return rows[a].Obj("episodeFile").Int("customFormatScore") < rows[b].Obj("episodeFile").Int("customFormatScore")
			})
		}
	}
	var out []Target
	seen := map[string]bool{}
	for _, o := range rows {
		if o.Int("id") <= 0 || o["monitored"] == false || !sonarr && !o.Bool("hasFile") {
			continue
		}
		t := s.target(o)
		t.Key = "upg:" + arr.ID(t.ID)
		if sonarr && s.inst.String("checked_search") == "off" && t.Series > 0 && integer(o["seasonNumber"]) {
			t.Kind = "season"
			t.Key = seasonKey(t)
		}
		if !seen[t.Key] && s.eligible(&t, !cutoff) {
			out = append(out, t)
			seen[t.Key] = true
			if len(out) == s.limit {
				break
			}
		}
	}
	return out, nil
}
func integer(x any) bool {
	switch n := x.(type) {
	case int, int64:
		return true
	case float64:
		return n == float64(int64(n))
	}
	return false
}
func (s *selection) upgrades(ctx context.Context) ([]Target, error) {
	mode := s.inst.String("upgrade_source")
	if mode != "both" {
		return s.source(ctx, mode == "wanted_list_only")
	}
	a, e := s.source(ctx, true)
	b, f := s.source(ctx, false)
	if e != nil && f != nil {
		return nil, errSource
	}
	if e != nil {
		s.warn = "cutoff unavailable"
	}
	if f != nil {
		s.warn = "monitored items unavailable"
	}
	seen := map[string]bool{}
	var out []Target
	for _, t := range append(a, b...) {
		if !seen[t.Key] {
			seen[t.Key] = true
			out = append(out, t)
		}
	}
	rand.Shuffle(len(out), func(a, b int) { out[a], out[b] = out[b], out[a] })
	return out[:min(s.limit, len(out))], nil
}
