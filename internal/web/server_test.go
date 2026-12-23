package web

import (
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocs(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	s := New(d, Config{User: "admin", Password: "test"})
	defer s.Close()
	wasm := httptest.NewRecorder()
	s.ServeHTTP(wasm, httptest.NewRequest("GET", "/static/app.wasm", nil))
	if wasm.Code != 200 || wasm.Header().Get("Content-Type") != "application/wasm" || wasm.Header().Get("ETag") == "" {
		t.Fatal("missing browser asset or validator")
	}
	req := httptest.NewRequest("GET", "/static/app.wasm", nil)
	req.Header.Set("If-None-Match", wasm.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	s.ServeHTTP(cached, req)
	if cached.Code != 304 || cached.Body.Len() != 0 {
		t.Fatal("browser binary re-downloaded")
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if json.Unmarshal(schema, &spec) != nil || len(spec.Paths) != 40 {
		t.Fatal("invalid or incomplete API document")
	}
	for path, ops := range spec.Paths {
		for method := range ops {
			req := httptest.NewRequest(strings.ToUpper(method), path, nil)
			if _, pattern := s.Handler(req); pattern == "" {
				t.Errorf("missing route %s %s", method, path)
			}
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/login", strings.NewReader("username=admin&password=test"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.ServeHTTP(w, r)
	for _, p := range []string{"/api/docs", "/openapi.json"} {
		for _, signed := range []bool{false, true} {
			req := httptest.NewRequest("GET", p, nil)
			if signed {
				req.AddCookie(w.Result().Cookies()[0])
			}
			resp := httptest.NewRecorder()
			s.ServeHTTP(resp, req)
			if signed != (resp.Code == 200) || signed && !strings.Contains(resp.Body.String(), "/api/imports") {
				t.Fatal(p, resp.Code)
			}
		}
	}
}
