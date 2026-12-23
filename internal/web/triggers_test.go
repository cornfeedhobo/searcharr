package web

import (
	"net/http/httptest"
	"testing"
)

func TestTriggerParams(t *testing.T) {
	for q, want := range map[string]int{"": 200, "?skill=no": 400, "?force=x": 422, "?skill=verify_commands": 200} {
		r := httptest.NewRequest("POST", "/"+q, nil)
		_, _, code := triggerParams(r)
		if code != want {
			t.Fatal(q, code)
		}
	}
}
