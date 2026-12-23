//go:build e2e

package release

import (
	"encoding/json"
	"fmt"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const revision = "0123456789abcdef0123456789abcdef01234567"

type mockHub struct {
	sync.Mutex
	release            map[string]any
	files              map[int][]byte
	tip                string
	failUpload         bool
	interrupt, offline bool
	extra              []map[string]any
}

func (m *mockHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.Lock()
	defer m.Unlock()
	if m.offline {
		http.Error(w, "interrupted", http.StatusServiceUnavailable)
		return
	}
	if m.interrupt && r.Method != "GET" && r.URL.Path != "/releases/generate-notes" {
		m.offline = true
	}
	encode := json.NewEncoder(w).Encode
	switch {
	case strings.HasPrefix(r.URL.Path, "/git/ref/"):
		tip := m.tip
		if tip == "" {
			tip = revision
		}
		fmt.Fprintf(w, `{"object":{"type":"commit","sha":"%s"}}`, tip)
	case r.URL.Path == "/releases/generate-notes":
		encode(map[string]string{"body": "generated changes"})
	case r.URL.Path == "/releases" && r.Method == "GET":
		releases := append([]map[string]any{}, m.extra...)
		if m.release != nil {
			releases = append(releases, m.release)
		}
		encode(releases)
	case r.URL.Path == "/releases" && r.Method == "POST":
		if m.release != nil {
			http.Error(w, "duplicate", 409)
			return
		}
		json.NewDecoder(r.Body).Decode(&m.release)
		m.release["id"] = 1
		m.release["assets"] = []any{}
		encode(m.release)
	case r.URL.Path == "/releases/1/assets" && r.Method == "POST":
		b, _ := io.ReadAll(r.Body)
		id := len(m.files) + 1
		m.files[id] = b
		asset := map[string]any{"id": id, "name": r.URL.Query().Get("name"), "state": "uploaded"}
		m.release["assets"] = append(m.release["assets"].([]any), asset)
		if m.failUpload {
			m.failUpload = false
			http.Error(w, "lost reply", 503)
			return
		}
		encode(asset)
	case strings.HasPrefix(r.URL.Path, "/releases/assets/"):
		id, _ := strconv.Atoi(filepath.Base(r.URL.Path))
		w.Write(m.files[id])
	case r.URL.Path == "/releases/1":
		if r.Method == "PATCH" {
			m.release["draft"] = false
		}
		encode(m.release)
	default:
		http.NotFound(w, r)
	}
}
func client(t *testing.T, hub *mockHub, reg string) func(string, bool) {
	t.Setenv("AUTH_PASSWORD", marker)
	t.Setenv("SECRET_KEY", marker)
	return publisherClient(t, hub, reg, "1.2.10", revision)
}
func publisherClient(t *testing.T, hub *mockHub, reg, v, revision string) func(string, bool) {
	api := httptest.NewServer(hub)
	t.Cleanup(api.Close)
	work := t.TempDir()
	cli := work + "/release"
	fixture.Run(t, "go", "build", "-o", cli, "./internal/release")
	dir := work + "/candidate"

	fixture.Run(t, "make", "candidate", "CANDIDATE="+dir, "VERSION="+v, "REVISION="+revision)
	event := work + "/event.json"
	os.WriteFile(event, []byte(`{"created":true}`), 0600)
	t.Setenv("CANDIDATE", dir)
	t.Setenv("GITHUB_EVENT_PATH", event)
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv("GITHUB_REF", "refs/tags/v"+v)
	t.Setenv("GITHUB_REPOSITORY", "cornfeedhobo/searcharr")
	t.Setenv("GITHUB_RUN_ID", "42")
	t.Setenv("GITHUB_SHA", revision)
	t.Setenv("VERSION", v)
	t.Setenv("REVISION", revision)
	t.Setenv("FIXTURE_API", api.URL)
	t.Setenv("FIXTURE_REGISTRY", reg)
	t.Setenv("RELEASE_STATE", work+"/state.json")
	return func(action string, ok bool) {
		t.Helper()
		cmd := exec.Command(cli, action)
		cmd.Dir = fixture.Root()
		out, e := cmd.CombinedOutput()
		clean(t, "release output", out)
		if (e == nil) != ok {
			t.Fatalf("%s: %v %s", action, e, out)
		}
	}
}
func TestPublication(t *testing.T) {
	// Cut the connection after each immutable tag, leaving completed uploads intact.
	addr, err := url.Parse("http://" + fixture.Registry(t))
	if err != nil {
		t.Fatal(err)
	}
	var offline atomic.Bool
	proxy := httputil.NewSingleHostReverseProxy(addr)
	proxy.ModifyResponse = func(resp *http.Response) error {
		r := resp.Request
		if r.Method == "PUT" && strings.Contains(r.URL.Path, "/manifests/") {
			if resp.StatusCode/100 == 2 && !strings.HasPrefix(filepath.Base(r.URL.Path), "sha256") {
				offline.Store(true)
			}
		}
		return nil
	}
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			http.Error(w, "interrupted", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer gate.Close()
	reg := strings.TrimPrefix(gate.URL, "http://")
	hub := &mockHub{files: map[int][]byte{}, failUpload: true, interrupt: true}
	run := client(t, hub, reg)
	run("package", true)
	run("stage", true)
	audit(t, os.Getenv("CANDIDATE"))
	state, e := os.ReadFile(os.Getenv("RELEASE_STATE"))
	if e != nil {
		t.Fatal(e)
	}
	clean(t, "staged state", state)
	t.Setenv("GITHUB_RUN_ID", "99")
	run("registry", false)
	t.Setenv("GITHUB_RUN_ID", "42")
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	run("registry", false)
	t.Setenv("GITHUB_EVENT_NAME", "push")
	for _, tag := range []string{"/docker:1.2.10", "/docker:v1.2.10", "/helm:1.2.10"} {
		run("registry", false)
		if !offline.Swap(false) {
			t.Fatal("expected interrupted write", tag)
		}
		fixture.Run(t, "oras", "resolve", "--plain-http", reg+tag)
	}
	run("registry", true)
	// Resume after creating the draft, each of four attachments and the final publication.
	for i := 0; i < 6; i++ {
		run("release", false)
		hub.Lock()
		if !hub.offline || len(hub.files) != min(i, 4) {
			t.Errorf("unexpected release state after write %d", i+1)
		}
		hub.offline = false
		hub.Unlock()
	}
	run("release", true)
	run("registry", true)
	run("release", true)
	hub.Lock()
	if len(hub.files) != 4 || hub.release["draft"] != false || hub.release["name"] != "Searcharr v1.2.10" || !strings.Contains(hub.release["body"].(string), "generated changes") {
		t.Error("incomplete release")
	}
	hub.files[1] = []byte("conflict")
	hub.Unlock()
	run("registry", false)
	a := fixture.Run(t, "oras", "resolve", "--plain-http", reg+"/docker:v1.2.10")
	if b := fixture.Run(t, "oras", "resolve", "--plain-http", reg+"/docker:1.2.10"); a != b {
		t.Fatal("image tags differ")
	}
	if got := fixture.Run(t, "oras", "repo", "tags", "--plain-http", reg+"/docker"); strings.Contains(got, "latest") {
		t.Fatal("release moved latest")
	}
	fixture.Run(t, "helm", "pull", "--plain-http", "oci://"+reg+"/helm", "--version", "1.2.10", "-d", t.TempDir())
}

func TestMainPublication(t *testing.T) {
	reg := fixture.Registry(t)
	hub := &mockHub{}
	resolve := func(tag string) string { return fixture.Run(t, "oras", "resolve", "--plain-http", reg+"/docker:"+tag) }
	for i, sha := range []string{revision, strings.Repeat("a", 40)} {
		run := publisherClient(t, hub, reg, "dev", sha)
		t.Setenv("GITHUB_REF", "refs/heads/main")
		run("stage", true)
		run("registry", true)
		if resolve("latest") != resolve("sha-"+revision) {
			t.Fatal("stale promotion")
		}
		if i == 1 && resolve("sha-"+sha) == resolve("latest") {
			t.Fatal("missing stale commit image")
		}
	}
}
