package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHealthcheck(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.URL.Path != "/login" || r.Header.Get("Authorization") != "" {
			t.Error("bad probe")
		}
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(200)
		case 2:
			http.Redirect(w, r, "/private", 302)
		case 3:
			<-r.Context().Done()
		}
	}))
	defer s.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	for i := 0; i < 4; i++ {
		if i == 3 {
			s.Close()
		}
		start := time.Now()
		if e := healthcheck(s.URL); (e == nil) != (i == 0) || time.Since(start) >= 3*time.Second {
			t.Fatal(i, e)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("unexpected redirect")
	}
}
