package integration

import (
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

type api struct {
	h      *web.Server
	cookie *http.Cookie
}

func login(t *testing.T, h *web.Server) api {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/login", strings.NewReader("username=admin&password=test"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(w, r)
	if w.Code != 302 {
		t.Fatal(w.Code)
	}
	return api{h, w.Result().Cookies()[0]}
}
func (a api) call(method, path string, data any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(data)
	r := httptest.NewRequest(method, "/api"+path, strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(a.cookie)
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	return w
}
func (a api) check(t *testing.T, method, path string, data any, want int) arr.Object {
	t.Helper()
	w := a.call(method, path, data)
	if w.Code != want || strings.Contains(w.Body.String(), "private-key") {
		t.Fatalf("%s %s = %d (expected %d)", method, path, w.Code, want)
	}
	var result arr.Object
	json.Unmarshal(w.Body.Bytes(), &result)
	return result
}
func TestInstances(t *testing.T) {
	d := database(t)
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	s := fakearr.New(t, "Sonarr")
	other := fakearr.New(t, "Sonarr")
	v := arr.Object{"name": "Series", "type": "sonarr", "url": s.URL + "/", "api_key": "private-key", "enabled": false}
	race := func(method string, paths []string) {
		var wg sync.WaitGroup
		var codes [2]int
		for i, p := range paths {
			wg.Go(func() { codes[i] = a.call(method, p, v).Code })
		}
		wg.Wait()
		slices.Sort(codes[:])
		if codes[0] >= 300 || codes[1] != 409 {
			t.Fatal(codes)
		}
	}
	race("POST", []string{"/instances", "/instances"})
	var id int64
	d.QueryRow(t.Context(), "select id from instances").Scan(&id)
	p := "/instances/" + arr.ID(id)
	v["api_key"] = ""
	a.check(t, "PUT", p, v, 200)
	a.check(t, "GET", p+"/test", nil, 200)
	s.Set("GET /system/status", arr.Object{"version": "private-key", "appName": "Sonarr"})
	a.check(t, "GET", p+"/test", nil, 502)
	v["url"] = other.URL
	a.check(t, "PUT", p, v, 400)
	v["confirm_same_library"] = true
	a.check(t, "PUT", p, v, 400)
	v["api_key"] = "new-key"
	a.check(t, "PUT", p, v, 200)
	a.check(t, "GET", p+"/test", nil, 200)
	if other.Requests("GET /system/status")[0].Key != "new-key" {
		t.Fatal("wrong key")
	}
	delete(v, "confirm_same_library")
	v["url"] = s.URL
	second := a.check(t, "POST", "/instances", v, 201)
	v["url"] = "http://localhost:9"
	v["confirm_same_library"] = true
	race("PUT", []string{p, "/instances/" + arr.ID(second.Int("id"))})
	v["type"] = "radarr"
	a.check(t, "PUT", p, v, 422)
	a.check(t, "DELETE", p, nil, 204)
}
