//go:build e2e

// Package fixture provisions only temporary local resources for Go end-to-end tests.
package fixture

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func Root() string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(f), "../../.."))
}
func Candidate(t *testing.T) string {
	p := os.Getenv("CANDIDATE")
	if !filepath.IsAbs(p) {
		t.Fatal("run make e2e with an absolute CANDIDATE")
	}
	return p
}
func Identity() string {
	v, r := os.Getenv("VERSION"), os.Getenv("REVISION")
	if v == "" {
		v = "dev"
	}
	if r == "" {
		r = "unknown"
	}
	return "searcharr " + v + " (commit " + r + ")"
}
func Run(t *testing.T, prog string, args ...string) string {
	t.Helper()
	cmd := exec.Command(prog, args...)
	cmd.Dir = Root()
	out, e := cmd.Output()
	if e != nil {
		var msg string
		if ex, ok := e.(*exec.ExitError); ok {
			msg = string(ex.Stderr)
		}
		t.Fatalf("%s %s: %s %s", prog, args[0], e, msg)
	}
	return strings.TrimSpace(string(out))
}
func Wait(t *testing.T, d time.Duration, ok func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if ok() {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("timed out waiting for fixture")
}
func container(t *testing.T, port string, args ...string) (string, string) {
	t.Helper()
	id := Run(t, "docker", append([]string{"run", "-d", "--rm", "-p", "127.0.0.1::" + port}, args...)...)
	t.Cleanup(func() { exec.Command("docker", "stop", id).Run() })
	return id, Run(t, "docker", "port", id, port+"/tcp")
}
func Postgres(t *testing.T) string { _, url := Database(t); return url }
func Database(t *testing.T) (string, string) {
	id, addr := container(t, "5432", "-e", "POSTGRES_PASSWORD=synthetic", "-e", "POSTGRES_DB=searcharr_test", "postgres:17-alpine")
	Wait(t, 30*time.Second, func() bool {
		return exec.Command("docker", "exec", id, "pg_isready", "-h", "127.0.0.1", "-U", "postgres", "-d", "searcharr_test").Run() == nil
	})
	return id, "postgres://postgres:synthetic@" + addr + "/searcharr_test?sslmode=disable"
}
func Registry(t *testing.T) string {
	_, addr := container(t, "5000", "registry:2")
	Wait(t, 20*time.Second, func() bool { return exec.Command("oras", "repo", "ls", "--plain-http", addr).Run() == nil })
	return addr
}
func Image(t *testing.T) string { return Pull(t, Registry(t)) }
func Pull(t *testing.T, addr string) string {
	path := filepath.Join(Candidate(t), "image")
	data, e := os.ReadFile(filepath.Join(path, "index.json"))
	if e != nil {
		t.Fatal(e)
	}
	var idx struct{ Manifests []struct{ Digest string } }
	if json.Unmarshal(data, &idx) != nil || len(idx.Manifests) != 1 {
		t.Fatal("bad index")
	}
	ref := addr + "/searcharr:local"
	Run(t, "oras", "cp", "--from-oci-layout", "--to-plain-http", path+"@"+idx.Manifests[0].Digest, ref)
	Run(t, "docker", "pull", "--platform", "linux/"+runtime.GOARCH, ref)
	t.Cleanup(func() { exec.Command("docker", "image", "rm", ref).Run() })
	return ref
}
