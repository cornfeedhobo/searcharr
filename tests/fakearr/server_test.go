package fakearr

import (
	"net/http"
	"testing"
)

func TestDrop(t *testing.T) {
	s := New(t, "Sonarr")
	s.Drop("POST /command")
	if _, err := http.Post(s.URL+"/api/v3/command", "application/json", nil); err == nil || s.Count("POST /command") != 1 {
		t.Fatal("expected lost reply")
	}
}
