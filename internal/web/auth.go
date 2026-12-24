package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type attempts struct {
	count       int
	last, until time.Time
}
type auth struct {
	mu  sync.Mutex
	bad map[string]attempts
}

func (s *Server) trustedProxy(ip netip.Addr) bool {
	for _, p := range s.Proxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func (s *Server) validProxyToken(r *http.Request) bool {
	tokens := r.Header.Values("X-Forwarded-Token")
	return s.ProxyToken != "" && len(tokens) == 1 && hmac.Equal([]byte(tokens[0]), []byte(s.ProxyToken))
}
func (s *Server) clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip, _ := netip.ParseAddr(host)
	if !s.trustedProxy(ip) && !s.validProxyToken(r) {
		return host
	}
	// The token authenticates only the immediate peer.
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			break
		}
		host = addr.String()
		if !s.trustedProxy(addr) {
			break
		}
	}
	return host
}
func local(path string) string {
	u, e := url.Parse(path)
	if e != nil || !strings.HasPrefix(path, "/") || u.Host != "" || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n\t") || strings.ContainsAny(path, "\r\n") {
		return "/"
	}
	return path
}
func (s *Server) version(ctx context.Context) string {
	var v string
	s.DB.QueryRow(ctx, "select value from app_settings where key='token_version'").Scan(&v)
	return v
}
func (s *Server) token(name, version string, issued time.Time) string {
	ts := strconv.FormatInt(issued.Unix(), 10)
	mac := hmac.New(sha256.New, s.DB.Signing)
	mac.Write([]byte(strings.Join([]string{name, s.User, s.Password, version, ts}, "\x00")))
	return ts + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

const session = "searcharr_session"
const remember = "searcharr_remember"

func (s *Server) cookie(w http.ResponseWriter, name, v string, d time.Duration) {
	c := http.Cookie{Name: name, Value: v, Path: "/", Secure: s.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(d.Seconds())}
	if v == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, &c)
}
func (s *Server) valid(r *http.Request, name, ver string, age time.Duration) (time.Time, bool) {
	c, e := r.Cookie(name)
	if e != nil || ver == "" {
		return time.Time{}, false
	}
	raw, _, _ := strings.Cut(c.Value, ".")
	ts, e := strconv.ParseInt(raw, 10, 64)
	issued := time.Unix(ts, 0)
	elapsed := s.Now().Sub(issued)
	return issued.Add(age), e == nil && elapsed >= -5*time.Minute && elapsed < age && hmac.Equal([]byte(c.Value), []byte(s.token(name, ver, issued)))
}

type sessionInfo struct {
	version string
	expires time.Time
}
type sessionKey struct{}

func (s *Server) allow(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	if path == "/api/health" && (r.Method == http.MethodGet || r.Method == http.MethodHead) ||
		path == "/login" && r.Method == http.MethodHead {
		return true
	}
	if s.AuthDisabled {
		if s.ProxyToken != "" && !s.validProxyToken(r) {
			fail(w, http.StatusForbidden, "access denied")
			return false
		}
		return true
	}
	if path == "/login" || strings.HasPrefix(path, "/static/") {
		return true
	}
	ver := s.version(r.Context())
	if ver == "" {
		fail(w, 503, "storage unavailable")
		return false
	}
	expires, ok := s.valid(r, session, ver, 8*time.Hour)
	if !ok {
		_, ok = s.valid(r, remember, ver, 30*24*time.Hour)
		if ok {
			now := s.Now()
			expires = now.Add(8 * time.Hour)
			s.cookie(w, session, s.token(session, ver, now), 0)
		}
	}
	if ok {
		*r = *r.WithContext(context.WithValue(r.Context(), sessionKey{}, sessionInfo{ver, expires}))
		return true
	}
	next := r.URL.RequestURI()
	hx := r.Header.Get("HX-Request") == "true"
	if hx {
		u, e := url.Parse(r.Header.Get("HX-Current-URL"))
		if e == nil && u.Host == r.Host {
			next = u.RequestURI()
		}
	}
	dest := "/login?next=" + url.QueryEscape(local(next))
	if hx {
		w.Header().Set("HX-Redirect", dest)
	}
	if hx || strings.HasPrefix(path, "/api/") {
		fail(w, 401, "login required")
	} else {
		http.Redirect(w, r, dest, 302)
	}
	return false
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	now := s.Now()
	s.mu.Lock()
	a := s.bad[ip]
	if now.Sub(a.last) >= time.Hour {
		a = attempts{}
	}
	if now.Before(a.until) {
		s.mu.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(a.until.Sub(now).Round(time.Second)/time.Second)))
		fail(w, 429, "try again later")
		return
	}
	s.mu.Unlock()
	password := []byte(r.PostFormValue("password"))
	valid := false
	if strings.HasPrefix(s.Password, "$2") {
		valid = bcrypt.CompareHashAndPassword([]byte(s.Password), password[:min(72, len(password))]) == nil
	} else {
		actual, want := sha256.Sum256(password), sha256.Sum256([]byte(s.Password))
		valid = subtle.ConstantTimeCompare(actual[:], want[:]) == 1
	}
	if !valid || r.PostFormValue("username") != s.User || s.Password == "" {
		s.mu.Lock()
		if old := s.bad[ip]; now.Sub(old.last) < time.Hour {
			a = old
		}
		a.last = now
		a.count++
		if a.count >= 5 {
			a.until = now.Add(time.Duration(min(900, 30<<min(5, a.count-5))) * time.Second)
		}
		s.bad[ip] = a
		s.mu.Unlock()
		fail(w, 401, "invalid credentials")
		return
	}
	s.mu.Lock()
	delete(s.bad, ip)
	s.mu.Unlock()
	ver := s.version(r.Context())
	if ver == "" {
		fail(w, 503, "storage unavailable")
		return
	}
	s.cookie(w, session, s.token(session, ver, now), 0)
	if r.PostFormValue("remember") == "true" {
		s.cookie(w, remember, s.token(remember, ver, now), 30*24*time.Hour)
	} else {
		s.cookie(w, remember, "", 0)
	}
	http.Redirect(w, r, local(r.PostFormValue("next")), 302)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if _, e := s.DB.Exec(r.Context(), "update app_settings set value=(value::bigint+1)::text where key='token_version'"); e != nil {
		fail(w, 503, "storage unavailable")
		return
	}
	s.cookie(w, session, "", 0)
	s.cookie(w, remember, "", 0)
	http.Redirect(w, r, "/login", 303)
}
