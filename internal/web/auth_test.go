package web

import (
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	start := time.Now().UTC().Truncate(time.Second)
	now := start
	s := New(d, Config{User: "admin", Password: "secret", Proxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}, Now: func() time.Time { return now }})
	defer s.Close()
	req := func(method, path, password string, want int, cookies ...*http.Cookie) []*http.Cookie {
		t.Helper()
		v := url.Values{"username": {"admin"}, "password": {password}, "remember": {"true"}, "next": {"//other"}}
		r := httptest.NewRequest(method, path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Forwarded-For", "127.0.0.2")
		if password == "cross" {
			r.Header.Set("Origin", "https://other")
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Header().Get("Location"), "other") {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
		return w.Result().Cookies()
	}
	req("POST", "/login", "cross", 403)
	for range 5 {
		req("POST", "/login", "bad", 401)
	}
	req("POST", "/login", "secret", 429)
	now = now.Add(31 * time.Second)
	start = now
	cookies := req("POST", "/login", "secret", 302)
	if len(cookies) != 2 {
		t.Fatal("missing cookies")
	}
	now = start.Add(8*time.Hour - time.Second)
	req("GET", "/api/instances", "", 200, cookies[0])
	now = now.Add(time.Second)
	req("GET", "/api/instances", "", 401, cookies[0])
	now = start.Add(30*24*time.Hour - time.Second)
	req("GET", "/api/instances", "", 200, cookies[1])
	now = now.Add(time.Second)
	req("GET", "/api/instances", "", 401, cookies[1])
	cookies = req("POST", "/login", "secret", 302)
	s.Password = "other"
	req("GET", "/api/instances", "", 401, cookies...)
	s.Password = "secret"
	req("POST", "/logout", "", 303, cookies...)
	req("GET", "/api/instances", "", 401, cookies...)
}
