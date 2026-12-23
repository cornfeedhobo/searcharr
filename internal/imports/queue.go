package imports

import (
	"context"
	"crypto/rand"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"net"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Download struct {
	ID       string   `json:"download_id"`
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Added    string   `json:"added"`
	Client   string   `json:"client"`
	Size     int64    `json:"size"`
	Movie    int64    `json:"movie_id"`
	Series   int64    `json:"series_id"`
	Queues   []int64  `json:"queue_ids"`
	Episodes []int64  `json:"episode_ids"`
	Messages []string `json:"messages"`
	Token    string   `json:"confirmation_token"`
}
type key struct {
	id       int64
	download string
}
type token struct {
	k        key
	revision string
	until    time.Time
}
type cache struct {
	rev        string
	until      time.Time
	count      int
	starting   bool
	items      []Download
	proposals  map[string]Proposal
	generation int64
}
type Service struct {
	db      *store.DB
	now     func() time.Time
	edits   *sync.Mutex
	mu      sync.Mutex
	tokens  map[string]token
	busy    map[key]bool
	guards  map[key]guard
	tracked map[command]*tracking
	caches  map[int64]*cache
	slots   map[int64]chan struct{}
	loading map[int64]chan struct{}
}

func New(d *store.DB, now func() time.Time, edits *sync.Mutex) *Service {
	return &Service{db: d, now: now, edits: edits, tokens: map[string]token{}, busy: map[key]bool{}, guards: map[key]guard{}, tracked: map[command]*tracking{}, caches: map[int64]*cache{}, slots: map[int64]chan struct{}{}, loading: map[int64]chan struct{}{}}
}
func (s *Service) Invalidate(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.caches, id)
	for t, v := range s.tokens {
		if v.k.id == id {
			delete(s.tokens, t)
		}
	}
	for k := range s.tracked {
		if k.id == id {
			delete(s.tracked, k)
		}
	}
}
func unique[T comparable](a []T, v T) []T {
	if !slices.Contains(a, v) {
		a = append(a, v)
	}
	return a
}
func instant(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }
func group(rows []arr.Object) []Download {
	byID := map[string]*Download{}
	errs := map[string][]string{}
	for _, row := range rows {
		id, state := row.String("downloadId"), row.String("trackedDownloadState")
		if row.Int("id") <= 0 || strings.TrimSpace(id) == "" || strings.EqualFold(row.String("status"), "delay") || !(state == "importBlocked" || state == "importPending" && row.String("trackedDownloadStatus") == "warning") {
			continue
		}
		d := byID[id]
		if d == nil {
			d = &Download{ID: id, Title: row.String("title"), State: state}
			byID[id] = d
		}
		if d.Added == "" {
			d.Added = row.String("added")
		}
		if d.Client == "" {
			d.Client = row.String("downloadClient")
		}
		if d.Movie == 0 {
			d.Movie = row.Int("movieId")
		}
		if d.Series == 0 {
			d.Series = row.Int("seriesId")
		}
		d.Size = max(d.Size, row.Int("size"))
		d.Queues = unique(d.Queues, row.Int("id"))
		if ep := row.Int("episodeId"); ep > 0 {
			d.Episodes = unique(d.Episodes, ep)
		}
		for _, msg := range row.Rows("statusMessages") {
			lines := strs(msg["messages"])
			if len(lines) == 0 {
				lines = []string{msg.String("title")}
			}
			for _, line := range lines {
				if line != "" {
					d.Messages = unique(d.Messages, line)
				}
			}
		}
		if line := row.String("errorMessage"); line != "" {
			errs[id] = unique(errs[id], line)
		}
	}
	out := []Download{}
	for _, d := range byID {
		slices.Sort(d.Episodes)
		for _, e := range errs[d.ID] {
			d.Messages = unique(d.Messages, e)
		}
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		x, y := instant(a.Added), instant(b.Added)
		if x.IsZero() != y.IsZero() {
			return y.IsZero()
		}
		if !x.Equal(y) {
			return x.Before(y)
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.ID < b.ID
	})
	return out
}
func queue(ctx context.Context, i store.Instance, count bool) ([]Download, error) {
	if count {
		o, e := i.Client.Get(ctx, "/queue/status")
		if e == nil && o["errors"] == false && o["warnings"] == false && o["unknownErrors"] == false && o["unknownWarnings"] == false {
			return []Download{}, nil
		}
	}
	flag := "includeUnknownMovieItems"
	if i.String("type") == "sonarr" {
		flag = "includeUnknownSeriesItems"
	}
	var rows []arr.Object
	for page := int64(1); page <= 20; page++ {
		v, e := i.Client.Get(ctx, "/queue?page="+arr.ID(page)+"&pageSize=1000&"+flag+"=true")
		if e != nil {
			return nil, e
		}
		records := v.Rows("records")
		if records == nil {
			return nil, malformed
		}
		rows = append(rows, records...)
		if len(records) == 0 || v["totalRecords"] != nil && int64(len(rows)) >= v.Int("totalRecords") {
			return group(rows), nil
		}
	}
	return nil, malformed
}
func link(host string, i store.Instance) string {
	u, _ := url.Parse(i.Client.URL)
	h := (&url.URL{Host: host}).Hostname()
	if p := u.Port(); p != "" {
		h = net.JoinHostPort(h, p)
	} else if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	u.Host = h
	return u.String() + "/activity/queue"
}
func (s *Service) read(ctx context.Context, i store.Instance, count bool) (*cache, error) {
	id := i.ID()
	for {
		s.mu.Lock()
		if c := s.caches[id]; count && c != nil && c.rev == i.Revision() && s.now().Before(c.until) {
			s.mu.Unlock()
			return c, nil
		}
		if wait := s.loading[id]; wait != nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-wait:
				continue
			}
		}
		wait := make(chan struct{})
		s.loading[id] = wait
		old := s.caches[id]
		if old == nil {
			old = &cache{}
			s.caches[id] = old
		}
		s.mu.Unlock()
		rows, e := queue(ctx, i, count)
		c := &cache{items: rows, rev: i.Revision(), count: len(rows), proposals: map[string]Proposal{}, until: s.now().Add(50 * time.Second)}
		if e == nil && len(rows) == 0 {
			sys, _ := i.Client.Get(ctx, "/system/status")
			age := s.now().Sub(instant(sys.String("startTime")))
			c.starting = age >= 0 && age < 120*time.Second
		}
		s.mu.Lock()
		delete(s.loading, id)
		close(wait)
		if s.caches[id] != old {
			e = conflict
		} else if e == nil {
			s.caches[id] = c
		}
		s.mu.Unlock()
		return c, e
	}
}
func (s *Service) List(ctx context.Context, host string, count bool) (arr.Object, error) {
	all, e := s.db.Instances(ctx)
	if e != nil {
		return nil, e
	}
	out := []arr.Object{}
	total := 0
	complete := true
	at := s.now()
	for _, i := range all {
		v := arr.Object{"id": i.ID(), "name": i.String("name"), "type": i.String("type"), "enabled": i.Bool("enabled"), "queue_link": link(host, i), "starting": false, "downloads": []Download{}, "error": nil, "count": nil, "checked_at": at}
		out = append(out, v)
		if !i.Bool("enabled") {
			continue
		}
		c, e := s.read(ctx, i, count)
		if e != nil {
			v["error"] = "queue unavailable"
			complete = false
			continue
		}
		checked := c.until.Add(-50 * time.Second)
		v["checked_at"] = checked
		if checked.Before(at) {
			at = checked
		}
		v["starting"] = c.starting
		if c.starting {
			complete = false
			continue
		}
		v["count"] = c.count
		total += c.count
		if count {
			continue
		}
		items := slices.Clone(c.items)
		s.mu.Lock()
		for k, t := range s.tokens {
			if !s.now().Before(t.until) {
				delete(s.tokens, k)
			}
		}
		if s.caches[i.ID()] == c {
			for j := range items {
				d := &items[j]
				d.Token = rand.Text()
				s.tokens[d.Token] = token{key{i.ID(), d.ID}, i.Revision(), s.now().Add(10 * time.Minute)}
				d.Title = store.Redact(d.Title, i.Client.Key)
				d.Messages = slices.Clone(d.Messages)
				for n, msg := range d.Messages {
					d.Messages[n] = store.Redact(msg, i.Client.Key)
				}
			}
			v["downloads"] = items
		}
		s.mu.Unlock()
	}
	if count {
		return arr.Object{"total": total, "complete": complete, "per_instance": out, "checked_at": at}, nil
	}
	return arr.Object{"instances": out, "checked_at": at}, nil
}
func live(ctx context.Context, i store.Instance, id string) (Download, error) {
	rows, e := i.Client.List(ctx, "/queue/details")
	if e != nil {
		return Download{}, e
	}
	for _, d := range group(rows) {
		if d.ID == id {
			return d, nil
		}
	}
	return Download{}, conflict
}
