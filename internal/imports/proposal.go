package imports

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/checked"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
)

type Proposal struct {
	ID         string       `json:"download_id"`
	Title      string       `json:"title"`
	Target     string       `json:"target"`
	Candidates []arr.Object `json:"candidates"`
	Importable bool         `json:"importable"`
	Why        string       `json:"why_not"`
	Uncovered  []int64      `json:"uncovered_episodes"`
	Key        string       `json:"proposal_key"`
	Verdict    arr.Object   `json:"verdict"`
	Cached     bool         `json:"cached"`
	files      []arr.Object
	targetID   int64
	episodeIDs []int64
}

func strs(x any) []string {
	var out []string
	if vs, ok := x.([]any); ok {
		for _, v := range vs {
			if s, ok := v.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
func video(o arr.Object) bool {
	name := strings.ToLower(o.String("relativePath"))
	if name == "" {
		name = strings.ToLower(o.String("path"))
	}
	return o.Int("size") >= 52428800 && !strings.Contains(name, "sample") && slices.Contains([]string{".mkv", ".mp4", ".avi", ".mov", ".m4v", ".ts", ".wmv"}, path.Ext(name))
}
func evaluate(d Download, rows []arr.Object, sonarr bool) Proposal {
	p := Proposal{ID: d.ID, Title: d.Title, Candidates: []arr.Object{}, Verdict: arr.Object{"state": "unknown", "message": "incomplete target"}}
	var reasons, targets []string
	badTarget, badQuality, overlap, mixed := false, false, false, false
	seen := map[int64]bool{}
	var keys [][]any
	for _, o := range rows {
		var objections []string
		for _, v := range o.Rows("rejections") {
			reason := v.String("reason")
			if reason == "" {
				reason = "rejected by app"
			}
			objections = unique(objections, reason)
		}
		if o["rejections"] != nil && o.Rows("rejections") == nil {
			objections = append(objections, "invalid rejection data")
		}
		m, show := o.Obj("movie"), o.Obj("series")
		mid, sid := m.Int("id"), show.Int("id")
		if mid == 0 {
			mid = o.Int("movieId")
		}
		if sid == 0 {
			sid = o.Int("seriesId")
		}
		season := int64(-1)
		if n, ok := o["seasonNumber"].(float64); ok && n == float64(int64(n)) {
			season = int64(n)
		}
		ids := []int64{}
		var labels []string
		for _, ep := range o.Rows("episodes") {
			ids = append(ids, ep.Int("id"))
			labels = append(labels, fmt.Sprintf("S%02dE%02d", season, ep.Int("episodeNumber")))
		}
		slices.Sort(ids)
		slices.Sort(labels)
		target := m.String("title")
		if m.Int("year") > 0 {
			target += " (" + arr.ID(m.Int("year")) + ")"
		}
		if sonarr {
			target = show.String("title") + " " + strings.Join(labels, " ")
		}
		quality := o.Obj("quality")
		q := quality.Obj("quality")
		rev := quality.Obj("revision")
		isVideo := video(o)
		var langs []string
		for _, l := range o.Rows("languages") {
			langs = append(langs, l.String("name"))
		}
		p.Candidates = append(p.Candidates, arr.Object{"path": o.String("path"), "relative_path": o.String("relativePath"), "video": isVideo, "quality": q.String("name"), "target": target, "languages": langs, "release_group": o.String("releaseGroup"), "objections": objections})
		if !isVideo {
			continue
		}
		for _, v := range objections {
			reasons = unique(reasons, v)
		}
		targets = unique(targets, target)
		keys = append(keys, []any{o.String("path"), mid, sid, season, ids, q.Int("id"), rev.Int("version"), rev.Int("real"), rev.Bool("isRepack")})
		file := arr.Object{"path": o.String("path"), "folderName": o.String("folderName"), "quality": quality, "languages": o["languages"], "releaseGroup": o.String("releaseGroup"), "indexerFlags": o.Int("indexerFlags"), "downloadId": d.ID}
		if file["languages"] == nil {
			file["languages"] = []any{}
		}
		targetID := mid
		check := []int64{mid}
		if sonarr {
			targetID = sid
			check = ids
			file["seriesId"] = sid
			file["episodeIds"] = ids
			file["releaseType"] = o.String("releaseType")
			if season < 0 || len(ids) == 0 {
				badTarget = true
			}
		} else {
			file["movieId"] = mid
		}
		if targetID <= 0 {
			badTarget = true
		}
		if p.targetID != 0 && p.targetID != targetID {
			mixed = true
		}
		p.targetID = targetID
		for _, id := range check {
			if id <= 0 {
				badTarget = true
			}
			if seen[id] {
				overlap = true
			}
			seen[id] = true
			if sonarr {
				p.episodeIDs = unique(p.episodeIDs, id)
			}
		}
		if q.Int("id") <= 0 {
			badQuality = true
		}
		p.files = append(p.files, file)
	}
	if mixed || badTarget {
		p.targetID = 0
	}
	p.Target = strings.Join(targets, ", ")
	slices.Sort(p.episodeIDs)
	if len(p.episodeIDs) > 0 {
		for _, id := range d.Episodes {
			if !seen[id] {
				p.Uncovered = append(p.Uncovered, id)
			}
		}
	}
	switch {
	case len(p.files) == 0:
		p.Why = "no video files"
	case len(reasons) > 0:
		p.Why = strings.Join(reasons, ", ")
	case badTarget:
		p.Why = "incomplete target"
	case badQuality:
		p.Why = "missing quality"
	case overlap:
		p.Why = "overlapping targets"
	default:
		p.Importable = true
	}
	sort.Slice(keys, func(i, j int) bool { return store.Marshal(keys[i]) < store.Marshal(keys[j]) })
	if keys == nil {
		keys = [][]any{}
	}
	var buf strings.Builder
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.Encode(keys)
	sum := sha256.Sum256([]byte(strings.TrimSuffix(buf.String(), "\n")))
	p.Key = hex.EncodeToString(sum[:8])
	return p
}
func (s *Service) probe(ctx context.Context, i store.Instance, d Download) (Proposal, error) {
	s.mu.Lock()
	slots := s.slots[i.ID()]
	if slots == nil {
		slots = make(chan struct{}, 2)
		s.slots[i.ID()] = slots
	}
	s.mu.Unlock()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-time.After(120 * time.Second):
		return Proposal{}, &arr.Failure{Code: 503}
	case <-ctx.Done():
		return Proposal{}, ctx.Err()
	}
	rows, e := i.Client.List(ctx, "/manualimport?downloadId="+arr.Query(d.ID)+"&filterExistingFiles=true", 120*time.Second)
	if e != nil {
		return Proposal{}, e
	}
	if len(rows) == 0 {
		if _, e = live(ctx, i, d.ID); e != nil {
			return Proposal{}, e
		}
	}
	return evaluate(d, rows, i.String("type") == "sonarr"), nil
}
func (s *Service) Preview(ctx context.Context, i store.Instance, id string) (Proposal, error) {
	s.mu.Lock()
	c := s.caches[i.ID()]
	var d Download
	if c != nil && c.rev == i.Revision() && s.now().Before(c.until.Add(10*time.Second)) {
		if p, ok := c.proposals[id]; ok {
			s.mu.Unlock()
			p.Cached = true
			return p, nil
		}
		for _, o := range c.items {
			if o.ID == id {
				d = o
				break
			}
		}
	}
	s.mu.Unlock()
	if d.ID == "" {
		var e error
		d, e = live(ctx, i, id)
		if e != nil {
			return Proposal{}, e
		}
	}
	p, e := s.probe(ctx, i, d)
	if e != nil {
		return p, e
	}
	p.advice(ctx, i)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caches[i.ID()] != c {
		return Proposal{}, conflict
	}
	if c != nil && c.rev == i.Revision() && p.Verdict.String("state") != "unknown" {
		c.proposals[id] = p
	}
	return p, nil
}
func (p *Proposal) advice(ctx context.Context, i store.Instance) {
	if p.targetID == 0 || strings.TrimSpace(p.Title) == "" {
		return
	}
	p.Verdict = arr.Object{"state": "unknown", "message": "target or release metadata unavailable"}
	parsed, e := i.Client.Get(ctx, "/parse?title="+arr.Query(p.Title))
	if e != nil {
		return
	}
	s := i.Obj("checked_search_settings")
	r := arr.Object{"title": p.Title}
	var reasons, notes []string
	if i.String("type") == "radarr" {
		if len(parsed.Obj("parsedMovieInfo")) == 0 {
			return
		}
		movie, e := i.Client.Get(ctx, "/movie/"+arr.ID(p.targetID))
		if e != nil || movie.Int("id") != p.targetID {
			return
		}
		reasons = checked.Movie(s, movie, parsed, r)
		if parsed.Obj("movie").Int("id") == 0 {
			notes = append(notes, "unmapped title")
		}
	} else {
		info := parsed.Obj("parsedEpisodeInfo")
		if len(info) == 0 {
			return
		}
		show, e := i.Client.Get(ctx, "/series/"+arr.ID(p.targetID))
		if e != nil || show.Int("id") != p.targetID {
			return
		}
		query := "/episode?includeEpisodeFile=true"
		for _, id := range p.episodeIDs {
			query += "&episodeIds=" + arr.ID(id)
		}
		eps, e := i.Client.List(ctx, query)
		if e != nil {
			return
		}
		for _, id := range p.episodeIDs {
			if !slices.ContainsFunc(eps, func(o arr.Object) bool { return o.Int("id") == id }) {
				return
			}
		}
		history, e := i.Client.Get(ctx, "/history?downloadId="+arr.Query(p.ID)+"&eventType=1")
		for _, v := range history.Rows("records") {
			if v.Int("eventType") == 1 || v.String("eventType") == "grabbed" {
				if pub := v.Obj("data").String("publishedDate"); !instant(pub).IsZero() {
					r["publishDate"] = pub
					break
				}
			}
		}
		if e != nil {
			notes = append(notes, "history read failed")
		} else if r["publishDate"] == nil {
			notes = append(notes, "publication date unavailable")
		}
		if parsed.Obj("series").Int("id") == 0 {
			notes = append(notes, "unmapped title")
		}
		sort.Slice(eps, func(a, b int) bool {
			if eps[a].Int("seasonNumber") == eps[b].Int("seasonNumber") {
				return eps[a].Int("episodeNumber") < eps[b].Int("episodeNumber")
			}
			return eps[a].Int("seasonNumber") < eps[b].Int("seasonNumber")
		})
		for _, ep := range eps {
			if !slices.Contains(p.episodeIDs, ep.Int("id")) {
				continue
			}
			why, n := checked.Series(s, show, ep, parsed, r)
			for _, v := range why {
				reasons = unique(reasons, v)
			}
			for _, v := range n {
				notes = unique(notes, v)
			}
			if show.String("seriesType") != "daily" && !info.Bool("fullSeason") {
				for _, k := range []string{"episodeNumbers", "absoluteEpisodeNumbers"} {
					if nums, ok := info[k].([]any); ok && len(nums) > 0 {
						field := "episodeNumber"
						different := info["seasonNumber"] != nil && info.Int("seasonNumber") != ep.Int("seasonNumber")
						if k == "absoluteEpisodeNumbers" {
							field = "absoluteEpisodeNumber"
							different = false
						}
						if ep[field] != nil && (different || !slices.Contains(nums, ep[field]) || len(nums) != len(p.episodeIDs)) {
							notes = unique(notes, "episode numbering differs")
						}
						break
					}
				}
			}
		}
	}
	if slices.Contains(reasons, "existing file") {
		notes = unique(notes, "existing file")
		reasons = slices.DeleteFunc(reasons, func(s string) bool { return s == "existing file" })
	}
	state := "fits"
	if len(reasons) > 0 {
		state = "foreign"
	}
	details := []string{}
	for _, v := range reasons {
		details = append(details, p.Title+" → "+p.Target+" ("+v+")")
	}
	p.Verdict = arr.Object{"state": state, "reasons": reasons, "notes": notes, "details": details}
}
