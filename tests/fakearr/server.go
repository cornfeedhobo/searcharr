// Package fakearr serves scripted, synthetic Sonarr and Radarr responses.
package fakearr

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

type Request struct {
	Route, Key string
	Query      url.Values
	Body       []byte
}
type Server struct {
	*httptest.Server
	mu        sync.Mutex
	responses map[string]http.HandlerFunc
	requests  []Request
}

func New(t testing.TB, app string) *Server {
	s := &Server{responses: make(map[string]http.HandlerFunc)}
	s.Set("GET /system/status", map[string]any{"appName": app, "version": map[string]string{"Sonarr": "4", "Radarr": "6"}[app], "startTime": "2024-01-01T00:00:00Z"})
	for _, path := range []string{"command", "qualityprofile", "releaseprofile", "qualitydefinition", "customformat", "queue/details", "indexer", "health", "release", "manualimport"} {
		s.Set("GET /"+path, []any{})
	}
	s.Set("GET /config/indexer", map[string]any{})
	for _, path := range []string{"wanted/missing", "wanted/cutoff", "queue", "history"} {
		s.Set("GET /"+path, map[string]any{"records": []any{}, "totalRecords": 0})
	}
	s.Server = httptest.NewServer(s)
	t.Cleanup(s.Close)
	return s
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, path, ok := strings.Cut(r.URL.Path, "/api/v3")
	if !ok {
		http.NotFound(w, r)
		return
	}
	route := r.Method + " " + path
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, Request{route, r.Header.Get("X-Api-Key"), r.URL.Query(), body})
	h := s.responses[route]
	s.mu.Unlock()
	if h == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	h(w, r)
}
func (s *Server) Handle(route string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[route] = h
}
func (s *Server) Set(route string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	s.Handle(route, func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
}
func (s *Server) Drop(route string) {
	s.Handle(route, func(w http.ResponseWriter, r *http.Request) {
		c, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			c.Close()
		}
	})
}
func (s *Server) Requests(route string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Request
	for _, r := range s.requests {
		if r.Route == route || route == "" {
			out = append(out, r)
		}
	}
	return out
}
func (s *Server) Count(route string) int { return len(s.Requests(route)) }
