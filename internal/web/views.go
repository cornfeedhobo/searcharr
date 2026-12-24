package web

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/checked"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func boolean(r *http.Request, key string) (bool, bool) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return false, true
	}
	b, e := strconv.ParseBool(s)
	return b, e == nil
}
func filters(r *http.Request, view string) (store.Filter, bool) {
	q := r.URL.Query()
	f := store.Filter{View: view, Skill: q.Get("skill"), Kind: q.Get("item_type"), Mode: q.Get("mode"), Outcome: q.Get("outcome"), Query: strings.TrimSpace(q.Get("q")), Level: q.Get("level")}
	maxLimit := 200
	f.Limit = 50
	if view == "items" {
		maxLimit = 1000
		f.Limit = 500
	} else if view == "activity" || view == "searched" {
		f.Limit = 100
		maxLimit = 500
	}
	for k, p := range map[string]*int{"limit": &f.Limit, "offset": &f.Offset} {
		if q.Has(k) {
			n, e := strconv.Atoi(q.Get(k))
			if e != nil {
				return f, false
			}
			*p = n
		}
	}
	if q.Has("instance_id") && q.Get("instance_id") != "" {
		n, e := strconv.ParseInt(q.Get("instance_id"), 10, 64)
		if e != nil || n < 1 {
			return f, false
		}
		f.Instance = n
	}
	for k, p := range map[string]*bool{"debug": &f.Debug, "only_differences": &f.Different, "current_round": &f.Current} {
		var ok bool
		if *p, ok = boolean(r, k); !ok {
			return f, false
		}
	}
	for _, options := range [][2]string{{f.Kind, "movie episode series season"}, {f.Skill, "search_missing search_upgrades"}, {f.Level, "debug info warn error"}, {f.Mode, "dry_run active"}, {f.Outcome, "would_grab grabbed grab_uncertain grab_failed error changed_meanwhile no_results no_clean_hit"}} {
		if options[0] != "" && !slices.Contains(strings.Fields(options[1]), options[0]) {
			return f, false
		}
	}
	return f, f.Limit >= 1 && f.Limit <= maxLimit && f.Offset >= 0 && utf8.RuneCountInString(f.Query) <= 200
}
func (s *Server) viewRoutes() {
	s.HandleFunc("GET /api/activity/stream", s.stream)
	for _, route := range []string{"GET /api/history", "GET /api/history/items", "GET /api/searched", "GET /api/searched/count", "GET /api/activity", "DELETE /api/activity", "DELETE /api/history", "DELETE /api/searched", "DELETE /api/searched/{id}", "GET /history", "GET /searched", "GET /logs", "GET /help"} {
		s.HandleFunc(route, s.views)
	}
}
func (s *Server) views(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	name := strings.Split(path, "/")[1]
	api := strings.HasPrefix(r.URL.Path, "/api/")
	if name == "help" {
		s.page(w, "help.html", nil)
		return
	}
	if name == "logs" {
		name = "activity"
	}
	if path == "/history/items" || path == "/history" && !api && r.URL.Query().Get("runs") != "true" {
		name = "items"
	}
	f, ok := filters(r, name)
	if !ok {
		fail(w, 422, "invalid filters")
		return
	}
	ctx := r.Context()
	if r.Method == "DELETE" || path == "/searched/count" {
		var v any
		var e error
		if path == "/searched/count" {
			v, e = s.DB.Counts(ctx, f.Instance)
		} else {
			id := pathID(r)
			if r.PathValue("id") != "" && id <= 0 {
				fail(w, 422, "invalid id")
				return
			}
			v, e = s.DB.Clear(ctx, name, id)
		}
		if e != nil {
			problem(w, e)
			return
		}
		respond(w, 200, v)
		return
	}
	data := []arr.Object{}
	n, e := s.DB.Read(ctx, f, func(o arr.Object) error {
		if name == "checked-search" {
			settings, _ := checked.Settings(o.Obj("current_settings"))
			o["settings_changed"] = o.String("settings_fingerprint") != "" && o.String("settings_fingerprint") != checked.Fingerprint(o.String("app_type"), settings)
			delete(o, "current_settings")
			delete(o, "current_id")
		}
		data = append(data, o)
		return nil
	})
	if e != nil {
		problem(w, e)
		return
	}
	if api {
		if name != "activity" && name != "history" {
			w.Header().Set("X-Total-Count", strconv.Itoa(n))
		}
		respond(w, 200, data)
		return
	}
	link := func(off int) string { q := r.URL.Query(); q.Set("offset", strconv.Itoa(off)); return "?" + q.Encode() }
	v := arr.Object{"items": data, "count": n, "view": name, "query": f.Query, "instance": r.URL.Query().Get("instance_id"), "debug": f.Debug, "params": r.URL.RawQuery}
	if name == "checked-search" {
		list, err := s.DB.Instances(ctx)
		if err != nil {
			problem(w, err)
			return
		}
		var items []arr.Object
		for _, i := range list {
			items = append(items, i.Public())
		}
		v["instances"] = items
	}
	if f.Offset > 0 {
		v["prev"] = link(max(0, f.Offset-f.Limit))
	}
	if f.Offset+f.Limit < n {
		v["next"] = link(f.Offset + f.Limit)
	}
	s.page(w, map[string]string{"items": "history.html", "history": "history.html", "searched": "searched.html", "activity": "logs.html", "checked-search": "checked.html"}[name], v)
}
