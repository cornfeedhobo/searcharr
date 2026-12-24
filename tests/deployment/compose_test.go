//go:build e2e

package deployment

import (
	"crypto/rand"
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const composeFile = "deploy/compose/compose.yaml"

func composeEnv(t *testing.T) {
	t.Setenv("AUTH_DISABLED", "")
	t.Setenv("AUTH_PASSWORD", "synthetic-login")
	t.Setenv("POSTGRES_PASSWORD", "synthetic-db")
	t.Setenv("SECRET_KEY", "synthetic-external-key")
}
func TestComposeConfig(t *testing.T) {
	composeEnv(t)
	t.Setenv("FORWARDED_ALLOW_TOKEN", "synthetic-token")
	args := []string{"compose", "--env-file", "/dev/null", "-f", composeFile, "config", "--format", "json"}
	t.Run("POSTGRES_PASSWORD", func(t *testing.T) {
		t.Setenv("POSTGRES_PASSWORD", "")
		c := exec.Command("docker", args...)
		c.Dir = fixture.Root()
		if c.Run() == nil {
			t.Fatal("missing database password")
		}
	})
	t.Setenv("COMPOSE_PROJECT_NAME", "")
	raw := fixture.Run(t, "docker", args...)
	var config struct {
		Name     string
		Services map[string]struct {
			Environment map[string]string
			ReadOnly    bool `json:"read_only"`
			Restart     string
		}
	}
	if json.Unmarshal([]byte(raw), &config) != nil || config.Name != "searcharr" || !config.Services["searcharr"].ReadOnly || config.Services["searcharr"].Restart != "unless-stopped" {
		t.Fatal("compose defaults")
	}
	contains(t, raw, "--healthcheck", "127.0.0.1", "service_healthy", "pg_isready", "no-new-privileges", "ALL", "postgres:17-alpine")
	if config.Services["searcharr"].Environment["FORWARDED_ALLOW_TOKEN"] != "synthetic-token" {
		t.Fatal("missing proxy token")
	}
	if config.Services["searcharr"].Environment["AUTH_DISABLED"] != "false" {
		t.Fatal("login should default to enabled")
	}
	t.Setenv("AUTH_DISABLED", "true")
	t.Setenv("AUTH_PASSWORD", "")
	if json.Unmarshal([]byte(fixture.Run(t, "docker", args...)), &config) != nil || config.Services["searcharr"].Environment["AUTH_DISABLED"] != "true" {
		t.Fatal("cannot disable login without a password")
	}
	guide, e := os.ReadFile(filepath.Join(fixture.Root(), "specs/002-deployment-artifacts/quickstart.md"))
	if e != nil {
		t.Fatal(e)
	}
	_, tail, ok := strings.Cut(string(guide), "'.name == $p")
	if !ok {
		t.Fatal("missing preflight")
	}
	tail, _, _ = strings.Cut(tail, "'")
	for _, change := range []string{".", ".services.db.volumes=[]", `.services.db.volumes[0].source="other"`, `.services.db.volumes[0].type="bind"`, `.services.db.volumes[0].target="/other"`, ".services.db.volumes[0].read_only=true", ".services.db.volumes+=.services.db.volumes", `.volumes.data.name="other"`} {
		cmd := exec.Command("jq", "-e", "--arg", "p", "searcharr", "--arg", "v", "searcharr_data", change+" | (.name == $p"+tail+")")
		cmd.Stdin = strings.NewReader(raw)
		if (cmd.Run() == nil) != (change == ".") {
			t.Fatal(change)
		}
	}
}
func TestComposeMove(t *testing.T) {
	composeEnv(t)
	ref := fixture.Image(t)
	project := "s" + strings.ToLower(rand.Text())
	old := "tests/deployment/testdata/legacy/compose.yaml"
	override := filepath.Join(t.TempDir(), "image.yaml")
	if e := os.WriteFile(override, []byte("services:\n  searcharr:\n    image: "+ref+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	compose := func(f string, args ...string) string {
		return fixture.Run(t, "docker", append([]string{"compose", "--env-file", "/dev/null", "-p", project, "-f", f, "-f", override}, args...)...)
	}
	t.Cleanup(func() { compose(composeFile, "down", "-v") })
	start := func(f string) {
		compose(f, "up", "--no-build", "-d", "--wait", "--wait-timeout", "90")
		fixture.Wait(t, 30*time.Second, func() bool { return status("http://127.0.0.1:8000") == 200 })
	}
	start(old)
	seed(t, "http://127.0.0.1:8000")
	sql := func(s string) string {
		return compose(composeFile, "exec", "-T", "db", "psql", "-v", "ON_ERROR_STOP=1", "-U", "searcharr", "-Atc", s)
	}
	sql(progressSQL)
	volume := func(f string) string {
		return fixture.Run(t, "docker", "inspect", "-f", `{{range .Mounts}}{{if eq .Destination "/var/lib/postgresql/data"}}{{.Name}}{{end}}{{end}}`, compose(f, "ps", "-q", "db"))
	}
	initial := volume(old)
	if initial != project+"_data" {
		t.Fatal("project volume")
	}
	for _, f := range []string{composeFile, old} {
		compose(f, "stop", "searcharr")
		start(f)
		if volume(f) != initial || sql(recordSQL) != "1" {
			t.Fatal("lost original volume or state")
		}
	}
}
