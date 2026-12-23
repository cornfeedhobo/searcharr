package checked

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"slices"
	"strings"
	"time"
)

type candidate struct {
	release, summary      arr.Object
	reasons, notes, langs []string
	empty, wrong, failed  bool
}

func (c *candidate) gate(x Snapshot, sonarr bool) string {
	r := c.release
	_, langs := r["languages"].([]any)
	if r.Obj("quality") == nil || !langs {
		return "not mapped to this title"
	}
	ids := map[int64]bool{}
	if sonarr {
		if r.Int("seriesId") != x.Parent.Int("id") {
			return "not mapped to this title"
		}
		for _, m := range r.Rows("mappedEpisodeInfo") {
			id := m.Int("id")
			if id == 0 {
				id = m.Int("episodeId")
			}
			ids[id] = true
		}
		info := r.Obj("mappedEpisodeInfo")
		if values, ok := info["episodeIds"].([]any); ok {
			for _, v := range values {
				ids[arr.Object{"v": v}.Int("v")] = true
			}
		}
		if !ids[x.Media.Int("id")] {
			return "not mapped to this title"
		}
	} else if r.Int("movieId") != x.Media.Int("id") {
		return "not mapped to this title"
	}
	if r.Bool("fullSeason") {
		return "season pack"
	}
	if len(ids) > 1 {
		return "multi-episode release"
	}
	return ""
}
func (r *Runner) evaluate(ctx context.Context, x Snapshot, c *candidate) {
	rel := c.release
	title := rel.String("title")
	if reason := c.gate(x, r.Sonarr); reason != "" {
		c.reasons = []string{reason}
		return
	}
	c.empty = untitled(title)
	for _, l := range rel.Rows("languages") {
		name := strings.ToLower(l.String("name"))
		if name != "" && name != "unknown" {
			c.langs = append(c.langs, name)
		}
	}
	parsed, e := r.Client.Get(ctx, "/parse?title="+arr.Query(title))
	if e != nil {
		c.failed = true
		return
	}
	if !r.Sonarr {
		c.reasons = Movie(r.Settings, x.Media, parsed, rel)
		return
	}
	c.reasons, c.notes = Series(r.Settings, x.Parent, x.Media, parsed, rel)
	info := parsed.Obj("parsedEpisodeInfo")
	series := info.String("seriesTitle")
	_, year, country := splitSuffix(series, r.Settings, 0)
	if r.Settings.Bool("veto_namesake") && parsed.Obj("series").Int("id") == 0 && info.Int("year") == 0 && year == 0 && country == "" && series != "" {
		shows, e := r.contextRows(ctx, "/series")
		if e != nil {
			c.failed = true
			return
		}
		if namesake(series, title, x.Parent, shows, r.Settings) {
			c.reasons = append(c.reasons, "other series by name")
		}
	}
	if r.Settings.Bool("check_episode_title") && marker.MatchString(title) && !c.empty {
		name := tail(title, false)
		if len(titleWords(name, true)) < 2 {
			return
		}
		eps, e := r.contextRows(ctx, "/episode?seriesId="+arr.ID(x.Parent.Int("id")))
		if e != nil {
			c.failed = true
			return
		}
		wrong, note := episodeMatch(name, x.Parent, x.Media, eps)
		if wrong {
			c.wrong = true
			c.reasons = append(c.reasons, "other episode by title")
		} else if note {
			c.notes = append(c.notes, "episode title fits no episode")
		}
	}
}
func (r *Runner) contextRows(ctx context.Context, path string) ([]arr.Object, error) {
	if v, ok := r.cache[path]; ok {
		return v.rows, v.err
	}
	if path == "/series" && r.Names != nil {
		r.Names.mu.Lock()
		defer r.Names.mu.Unlock()
		if r.Names.revision == r.Revision && time.Now().Before(r.Names.until) {
			return r.Names.shows, nil
		}
	}
	v, e := r.Client.List(ctx, path, 120*time.Second)
	r.cache[path] = contextResult{v, e}
	if path == "/series" && e == nil && r.Names != nil {
		r.Names.shows = v
		r.Names.until = time.Now().Add(24 * time.Hour)
		r.Names.revision = r.Revision
	}
	return v, e
}
func (r *Runner) choose(ctx context.Context, x Snapshot, rows []arr.Object, res *Result) (arr.Object, bool) {
	var cs []*candidate
	for _, rel := range rows {
		if !rel.Bool("approved") {
			continue
		}
		v := arr.Object{"title": rel.String("title"), "indexer": rel.String("indexer"), "score": rel["customFormatScore"], "size": rel["size"], "quality": rel.Obj("quality").Obj("quality").String("name"), "arr_choice": len(cs) == 0, "chosen": false, "verdict": "unchecked"}
		cs = append(cs, &candidate{release: rel, summary: v})
		res.Candidates = append(res.Candidates, v)
	}
	limit := len(cs)
	if !r.Active {
		limit = min(limit, int(r.Settings.Int("dry_run_max_releases")))
	}
	pre := r.Sonarr && r.Settings.Bool("check_episode_title") && r.Settings.Bool("untitled_after_other_episode")
	var evidence [][]string
	if pre {
		for _, c := range cs[:limit] {
			if ctx.Err() != nil {
				return nil, true
			}
			r.evaluate(ctx, x, c)
			if c.wrong && !c.failed {
				evidence = append(evidence, c.langs)
			}
		}
	}
	var selected arr.Object
	bad := false
	for _, c := range cs[:limit] {
		if ctx.Err() != nil {
			return nil, true
		}
		if !pre {
			r.evaluate(ctx, x, c)
		}
		if c.empty && slices.ContainsFunc(evidence, func(l []string) bool { return subset(c.langs, l) }) {
			c.reasons = append(c.reasons, "episode numbering in doubt")
		}
		v := c.summary
		switch {
		case c.failed:
			v["verdict"] = "error"
			c.reasons = append(c.reasons, "parse error")
			bad = true
		case len(c.reasons) > 0:
			v["verdict"] = "rejected"
		default:
			v["verdict"] = "passed"
			if selected == nil {
				selected = c.release
				v["chosen"] = true
			}
		}
		v["reasons"], v["notes"] = c.reasons, c.notes
		if r.Active && selected != nil {
			break
		}
	}
	return selected, bad
}
