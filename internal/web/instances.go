package web

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"io"
	"net/http"
	"strconv"
	"strings"
)

//go:generate go run ./assets
//go:embed templates/* static/* static/app.wasm static/wasm_exec.js
var files embed.FS
var wasmETag = func() string {
	data, err := files.ReadFile("static/app.wasm")
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf(`"%x"`, sha256.Sum256(data))
}()

func (s *Server) page(w http.ResponseWriter, name string, v any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, v); err != nil {
		http.Error(w, "render failed", 500)
	}
}
func (s *Server) routes() {
	s.viewRoutes()
	s.checkedRoutes()
	s.HandleFunc("POST /api/instances/{id}/trigger", s.trigger)
	s.Handle("GET /static/", http.FileServerFS(files))
	if s.AuthDisabled {
		// The local liveness probe uses HEAD /login without storage.
		s.HandleFunc("HEAD /login", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
		s.Handle("GET /login", http.RedirectHandler("/", http.StatusFound))
	} else {
		s.bad = map[string]attempts{}
		s.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
			s.page(w, "login.html", arr.Object{"user": s.User, "next": local(r.URL.Query().Get("next"))})
		})
		s.HandleFunc("POST /login", s.login)
		s.HandleFunc("POST /logout", s.logout)
	}
	for _, p := range []string{"GET /{$}", "GET /instances", "GET /instances/{id}/card", "GET /instances/new", "GET /instances/{id}/edit", "POST /instances/new", "POST /instances/{id}/edit", "GET /api/instances", "POST /api/instances", "GET /api/instances/{id}", "PUT /api/instances/{id}", "DELETE /api/instances/{id}", "POST /api/instances/{id}/toggle", "POST /api/instances/{id}/toggle-skill", "GET /api/instances/{id}/status", "GET /api/instances/{id}/test"} {
		s.HandleFunc(p, s.instances)
	}
}
func object(r *http.Request) (arr.Object, bool) {
	var v arr.Object
	dec := json.NewDecoder(r.Body)
	if dec.Decode(&v) != nil || v == nil || dec.Decode(new(any)) != io.EOF {
		return nil, false
	}
	return v, true
}
func pathID(r *http.Request) int64 { n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64); return n }
func param(r *http.Request, key string) string {
	if v := r.URL.Query().Get(key); v != "" {
		return v
	}
	return r.PostFormValue(key)
}
func form(r *http.Request) (arr.Object, bool) {
	v := store.Defaults()
	for k, d := range v {
		x := r.PostFormValue(k)
		switch d.(type) {
		case int:
			n, e := strconv.Atoi(x)
			if e != nil {
				return nil, false
			}
			v[k] = n
		case bool:
			v[k] = x == "on"
		case arr.Object:
			if x == "" {
				delete(v, k)
				continue
			}
			var obj arr.Object
			if json.Unmarshal([]byte(x), &obj) != nil {
				return nil, false
			}
			v[k] = obj
		default:
			v[k] = x
		}
	}
	v["api_key"] = r.PostFormValue("api_key")
	if r.PostFormValue("confirm_same_library") == "on" {
		v["confirm_same_library"] = true
	}
	return v, true
}
func problem(w http.ResponseWriter, e error) {
	code := store.Code(e)
	msg := map[int]string{400: "supply a new key and confirm the same library", 404: "instance not found", 409: "duplicate destination or busy instance", 422: "invalid settings", 503: "storage unavailable"}[code]
	fail(w, code, msg)
}
func (s *Server) instances(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	path := r.URL.Path
	id := pathID(r)
	api := strings.HasPrefix(path, "/api/")
	if r.PathValue("id") != "" && id <= 0 {
		fail(w, 404, "instance not found")
		return
	}
	if r.Method == "GET" {
		if id == 0 && path != "/instances/new" {
			all, e := s.DB.Instances(ctx)
			if e != nil {
				problem(w, e)
				return
			}
			items := []arr.Object{}
			for _, i := range all {
				v := i.Public()
				v["agent_state"] = s.Jobs.State(i)
				items = append(items, v)
			}
			if api {
				respond(w, 200, items)
			} else {
				s.page(w, "dashboard.html", items)
			}
			return
		}
		if id == 0 {
			s.page(w, "instances.html", store.Defaults())
			return
		}
		i, e := s.DB.Instance(ctx, id)
		if e != nil {
			problem(w, e)
			return
		}
		v := i.Public()
		v["agent_state"] = s.Jobs.State(i)
		switch {
		case strings.HasSuffix(path, "/test"):
			o, err := s.Jobs.Health(ctx, i)
			if err != nil {
				code := arr.Status(err)
				switch code {
				case 403:
					code = 401
				case 401, 503, 504:
				default:
					code = 502
				}
				fail(w, code, "connection test failed")
				return
			}
			respond(w, 200, o)
		case strings.HasSuffix(path, "/status"):
			respond(w, 200, arr.Object{"connection_status": v["connection_status"], "last_seen_at": v["last_seen_at"], "agent_state": v["agent_state"]})
		case api:
			respond(w, 200, v)
		case strings.HasSuffix(path, "/card"):
			s.page(w, "card.html", v)
		default:
			s.page(w, "instances.html", v)
		}
		return
	}
	s.edits.Lock()
	defer s.edits.Unlock()
	if r.Method == "DELETE" {
		if e := s.Jobs.Delete(ctx, id); e != nil {
			problem(w, e)
			return
		}
		s.Imports.Invalidate(id)
		w.WriteHeader(204)
		return
	}
	var v arr.Object
	var ok bool
	partial := strings.HasSuffix(path, "/toggle") || strings.HasSuffix(path, "/toggle-skill")
	if partial {
		v = arr.Object{}
		if !r.URL.Query().Has("enabled") && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			v, ok = object(r)
			if !ok {
				fail(w, 422, "invalid toggle")
				return
			}
		}
		enabled, yes := v["enabled"].(bool)
		if !yes {
			var e error
			enabled, e = strconv.ParseBool(param(r, "enabled"))
			if e != nil {
				fail(w, 422, "invalid enabled")
				return
			}
		}
		key := "enabled"
		if strings.HasSuffix(path, "/toggle-skill") {
			skill := param(r, "skill")
			if skill == "" {
				skill = v.String("skill")
			}
			if skill != "missing" && skill != "upgrades" {
				fail(w, 400, "invalid skill")
				return
			}
			key = "search_" + skill + "_enabled"
		}
		v = arr.Object{key: enabled}
		ok = true
	} else if api {
		v, ok = object(r)
	} else {
		v, ok = form(r)
	}
	if !ok {
		fail(w, 422, "invalid fields")
		return
	}
	i, e := s.DB.Save(ctx, id, v, partial)
	if e != nil {
		if partial && store.Code(e) == 422 {
			fail(w, 409, "check job limit")
			return
		}
		problem(w, e)
		return
	}
	s.Imports.Invalidate(i.ID())
	s.Jobs.Reload(i)
	if !api {
		http.Redirect(w, r, "/", 303)
		return
	}
	if partial {
		for k, b := range v {
			out := arr.Object{"enabled": b}
			if k != "enabled" {
				out["skill"] = strings.TrimSuffix(strings.TrimPrefix(k, "search_"), "_enabled")
				out["status"] = "ok"
			}
			respond(w, 200, out)
		}
		return
	}
	code := 200
	if id == 0 {
		code = 201
	}
	respond(w, code, i.Public())
}
