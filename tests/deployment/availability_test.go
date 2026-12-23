//go:build e2e

package deployment

import (
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"net/http"
	"testing"
	"time"
)

func status(url string) int {
	c := http.Client{Timeout: 4 * time.Second}
	r, e := c.Get(url + "/api/health")
	if e != nil {
		return 0
	}
	r.Body.Close()
	return r.StatusCode
}
func checkAvailability(t *testing.T, sql func(string) string, pod func(string) string) {
	// The seeded offline media app must not affect readiness.
	fixture.Wait(t, time.Minute, func() bool { return pod("ready") == "true" })
	before := pod("restarts")
	sql("alter table app_settings rename to unavailable")
	fixture.Wait(t, time.Minute, func() bool { return pod("ready") == "false" && pod("endpoints") == "" })
	pod("probe")
	sql("alter table unavailable rename to app_settings")
	fixture.Wait(t, time.Minute, func() bool { return pod("ready") == "true" })
	if pod("restarts") != before {
		t.Fatal("liveness depends on queries")
	}
	sql("select pg_terminate_backend(pid) from pg_locks where locktype='advisory' and granted")
	fixture.Wait(t, 2*time.Minute, func() bool { return pod("ready") == "true" && pod("restarts") != before })
}
