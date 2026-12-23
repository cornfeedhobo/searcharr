package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReconcile(t *testing.T) {
	for _, c := range []struct {
		have        string
		readErr     error
		write, fail bool
	}{{"", nil, true, false}, {"a", nil, false, false}, {"b", nil, false, true}, {"", errors.New("offline"), false, true}} {
		need, e := missing(c.have, "a", c.readErr)
		if need != c.write || (e != nil) != c.fail {
			t.Errorf("%v", c)
		}
	}
}
func TestPromotion(t *testing.T) {
	for _, tips := range [][]string{{"old", "old"}, {"old", "new"}, {"new", "new"}} {
		reads, writes := 0, 0
		changed, e := promote("old", func() (string, error) { v := tips[reads]; reads++; return v, nil }, func() error { writes++; return nil })
		if e != nil || (writes == 1) != (tips[0] == "old") || changed != (tips[0] != tips[1]) {
			t.Fatal(tips)
		}
	}
}
func TestAnnotatedTag(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/git/ref/tags/v1.2.3":
			fmt.Fprint(w, `{"object":{"type":"tag","sha":"tag-id"}}`)
		case "/git/tags/tag-id":
			fmt.Fprint(w, `{"object":{"type":"commit","sha":"abc"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	got, e := (github{api: s.URL}).commit("refs/tags/v1.2.3")
	if e != nil || got != "abc" {
		t.Fatal(e, got)
	}
}
