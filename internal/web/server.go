package web

import (
	"context"
	_ "embed"
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/imports"
	"github.com/cornfeedhobo/searcharr/internal/search"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

//go:embed static-spec/openapi.yaml
var schema []byte

type Config struct {
	User, Password, Version string
	Secure                  bool
	Proxies                 []netip.Prefix
	ProxyToken              string
	Zone                    *time.Location
	Retention               int
	Now                     func() time.Time
}
type Server struct {
	*http.ServeMux
	Imports *imports.Service
	DB      *store.DB
	Config
	auth
	csrf   http.CrossOriginProtection
	edits  sync.Mutex
	Jobs   *search.Manager
	ctx    context.Context
	cancel context.CancelFunc
}

func New(db *store.DB, c Config) *Server {
	if c.Version == "" {
		c.Version = "dev"
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Zone == nil {
		c.Zone = time.UTC
	}
	s := &Server{ServeMux: http.NewServeMux(), DB: db, Config: c}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.bad = map[string]attempts{}
	s.Jobs = search.New(db, c.Zone, c.Now)
	s.routes()
	s.importRoutes()
	s.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(schema)
	})
	s.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		var spec struct {
			Paths map[string]map[string]struct{ Summary string }
		}
		if json.Unmarshal(schema, &spec) != nil {
			fail(w, 500, "invalid schema")
			return
		}
		page(w, "docs.html", spec.Paths)
	})
	s.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		v := map[string]string{"status": "ok", "app": "Searcharr", "version": c.Version}
		code := 200
		if !db.Ready(r.Context()) {
			v["status"] = "degraded"
			v["reason"] = "storage_unavailable"
			code = 503
		}
		respond(w, code, v)
	})
	return s
}
func (s *Server) Close() { s.cancel(); s.Jobs.Close() }
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/static/app.wasm" {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", wasmETag)
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if s.csrf.Check(r) != nil {
		fail(w, 403, "invalid origin")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" && !s.DB.Ready(r.Context()) {
		fail(w, 503, "storage unavailable")
		return
	}
	if s.allow(w, r) {
		s.ServeMux.ServeHTTP(w, r)
	}
}
func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	respond(w, code, map[string]string{"detail": msg})
}
