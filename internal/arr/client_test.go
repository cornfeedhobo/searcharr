package arr

import (
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestClient(t *testing.T) {
	s := fakearr.New(t, "Radarr")
	other := fakearr.New(t, "Sonarr")
	c := Client{URL: s.URL + "/path", Key: "sensitive"}
	for i, tc := range []struct {
		code    int
		body    string
		unknown bool
	}{{200, "{}", false}, {204, "", true}, {200, "{", true}, {200, "[]", true}, {500, "sensitive", true}, {400, "sensitive", false}, {302, "", false}} {
		s.Handle("POST /command", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/path/api/v3/command" || r.Header.Get("X-Api-Key") != c.Key {
				t.Error("credential pairing")
			}
			w.Header().Set("Location", other.URL+"/api/v3/command")
			w.WriteHeader(tc.code)
			w.Write([]byte(tc.body))
		})
		var out Object
		err := c.Call(t.Context(), "POST", "/command", Object{}, &out, 0)
		if Unknown(err) != tc.unknown || (err == nil) != (i == 0) || err != nil && strings.Contains(err.Error(), c.Key) {
			t.Fatal(i, err)
		}
	}
	s.Drop("POST /command")
	if !Unknown(c.Call(t.Context(), "POST", "/command", Object{}, nil, 0)) || s.Count("POST /command") != 8 || other.Count("") != 0 {
		t.Fatal("unexpected replay")
	}
	s.Handle("GET /slow", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	if Status(c.Call(t.Context(), "GET", "/slow", nil, nil, 20*time.Millisecond)) != 504 {
		t.Fatal("timeout")
	}
}
