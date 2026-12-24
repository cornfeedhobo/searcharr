package web

import (
	"bufio"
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

func TestAuthDisabled(t *testing.T) {
	d, err := store.Open(t.Context(), testdb.New(t), "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := New(d, Config{AuthDisabled: true})
	defer s.Close()
	check := func(method, path, origin string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%s %s got %d, want %d without cookies", method, path, w.Code, want)
		}
		return w
	}
	for _, path := range []string{"/", "/api/docs", "/openapi.json"} {
		body := check("GET", path, "", 200).Body.String()
		if strings.Contains(body, "/logout") || strings.Contains(body, "searcharr_session") || !strings.Contains(body, "Dashboard") {
			t.Fatalf("unexpected content at %s", path)
		}
	}
	check("HEAD", "/login", "", 200)
	if check("GET", "/login", "", 302).Header().Get("Location") != "/" {
		t.Fatal("login should redirect to dashboard")
	}
	check("POST", "/login", "", 405)
	check("POST", "/logout", "", 404)
	check("GET", "/api/instances", "", 200)
	check("DELETE", "/api/activity", "https://other", 403)
	check("DELETE", "/api/activity", "https://example.com", 200)

	server := httptest.NewServer(s)
	defer server.Close()
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get(server.URL + "/api/activity/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if err := d.Log(t.Context(), 0, "system", "info", "", "stream test"); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), "data: ") && strings.Contains(lines.Text(), "stream test") {
			return
		}
	}
	t.Fatal("no activity event", lines.Err())
}

func TestProxyTokenAccess(t *testing.T) {
	d, err := store.Open(t.Context(), testdb.New(t), "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	const token = "synthetic-proxy-secret"
	cfg := Config{AuthDisabled: true, ProxyToken: token, Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	s := New(d, cfg)
	defer s.Close()
	check := func(method, path string, want int, tokens ...string) {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		r.Header["X-Forwarded-Token"] = tokens
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || len(w.Result().Cookies()) != 0 || strings.Contains(w.Body.String(), token) {
			t.Fatalf("%s %s got %d, want %d without cookies or token disclosure", method, path, w.Code, want)
		}
	}
	check("HEAD", "/login", 200)
	check("GET", "/api/health", 200)
	for _, path := range []string{"/", "/login", "/api/docs", "/openapi.json", "/static/app.css", "/api/activity/stream", "/api/instances"} {
		check("GET", path, 403)
	}
	check("GET", "/", 403, "")
	check("GET", "/", 403, "wrong")
	check("GET", "/", 403, token, token)
	check("GET", "/", 200, token)
	check("GET", "/openapi.json", 200, token)
	check("DELETE", "/api/activity", 403)
	check("DELETE", "/api/activity", 200, token)
}

func TestSessions(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	start := time.Now().UTC().Truncate(time.Second)
	now := start
	s := New(d, Config{User: "admin", Password: "secret", ProxyToken: "proxy-secret", Now: func() time.Time { return now }})
	defer s.Close()
	r := httptest.NewRequest("GET", "/api/instances", nil)
	r.Header.Set("X-Forwarded-Token", s.ProxyToken)
	denied := httptest.NewRecorder()
	s.ServeHTTP(denied, r)
	if denied.Code != 401 {
		t.Fatal("proxy token bypassed built-in login")
	}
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
