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

func TestClientIP(t *testing.T) {
	const peer = "192.0.2.1"
	const client = "203.0.113.5"
	s := &Server{Config: Config{Proxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, ProxyToken: "secret"}}
	for _, tc := range []struct {
		name, remote, forwarded, want string
		tokens                        []string
	}{
		{"untrusted", peer, client, peer, nil},
		{"wrong token", peer, client, peer, []string{"wrong"}},
		{"duplicate token", peer, client, peer, []string{"secret", "secret"}},
		{"token", peer, "192.0.2.9, " + client, client, []string{"secret"}},
		{"new gateway", "192.0.2.2", client, client, []string{"secret"}},
		{"invalid address", peer, client + ", invalid", peer, []string{"secret"}},
		{"trusted chain", "10.0.0.1", client + ", 10.0.0.2", client, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/login", nil)
			r.RemoteAddr = tc.remote + ":1234"
			r.Header.Set("X-Forwarded-For", tc.forwarded)
			r.Header["X-Forwarded-Token"] = tc.tokens
			if got := s.clientIP(r); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSessions(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	start := time.Now().UTC().Truncate(time.Second)
	now := start
	s := New(d, Config{User: "admin", Password: "secret", Now: func() time.Time { return now }})
	defer s.Close()
	req := func(method, path, password string, want int, cookies ...*http.Cookie) []*http.Cookie {
		t.Helper()
		v := url.Values{"username": {"admin"}, "password": {password}, "remember": {"true"}, "next": {"//other"}}
		r := httptest.NewRequest(method, path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://"+r.Host)
		switch password {
		case "cross":
			r.Header.Set("Origin", "https://other")
		case "cross-site":
			r.Header.Set("Sec-Fetch-Site", "cross-site")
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
	req("POST", "/login", "cross-site", 403)
	for range 5 {
		req("POST", "/login", "bad", 401)
	}
	spoof := httptest.NewRequest("POST", "/login", nil)
	spoof.Header.Set("X-Forwarded-Token", "")
	spoof.Header.Set("X-Forwarded-For", "203.0.113.5")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, spoof)
	if w.Code != 429 {
		t.Fatalf("empty token bypassed throttling, got %d", w.Code)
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
