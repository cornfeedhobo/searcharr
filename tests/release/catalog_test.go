//go:build e2e

package release

import (
	"bytes"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCatalog(t *testing.T) {
	reg := fixture.Registry(t)
	hub := &mockHub{files: map[int][]byte{}}

	run := client(t, hub, reg)
	original := os.Getenv("CANDIDATE")
	for i, v := range []string{"1.2.9", "1.2.10"} {
		dir := original
		if i == 0 {
			dir = t.TempDir()
			fixture.Run(t, "make", "candidate", "CANDIDATE="+dir, "VERSION="+v, "REVISION="+revision)
		}
		t.Setenv("CANDIDATE", dir)
		t.Setenv("VERSION", v)
		t.Setenv("GITHUB_REF", "refs/tags/v"+v)
		t.Setenv("RELEASE_STATE", filepath.Join(t.TempDir(), "state.json"))
		for _, action := range []string{"package", "stage", "registry", "release"} {
			run(action, true)
		}
		hub.Lock()
		hub.extra = append(hub.extra, hub.release)
		hub.release = nil
		hub.Unlock()
	}
	for _, v := range []string{"1.2.9", "1.2.10"} {
		t.Cleanup(func() { exec.Command("docker", "image", "rm", reg+"/searcharr:"+v).Run() })
	}
	cluster := fixture.Cluster(t, reg+"/searcharr:1.2.9")
	fixture.Load(t, cluster, reg+"/searcharr:1.2.10")
	t.Setenv("CATALOG_KUBECONFIG", os.Getenv("KUBECONFIG"))
	site := t.TempDir() + "/site"
	t.Setenv("SITE_DIR", site)
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	run("catalog", false)
	t.Setenv("GITHUB_REF", "refs/heads/main")
	run("catalog", true)
	audit(t, site)
	data, e := os.ReadFile(site + "/index.html")
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Index(data, []byte("1.2.10")) < 0 || bytes.Index(data, []byte("1.2.10")) >= bytes.Index(data, []byte("1.2.9")) {
		t.Fatal("incorrect download order")
	}
	s := httptest.NewServer(http.FileServer(http.Dir(site)))
	defer s.Close()
	fixture.Secret(t, "default", "synthetic-stable")
	t.Setenv("HELM_REPOSITORY_CONFIG", filepath.Join(t.TempDir(), "repositories.yaml"))
	t.Setenv("HELM_REPOSITORY_CACHE", t.TempDir())
	fixture.Run(t, "helm", "repo", "add", "staged", s.URL)
	fixture.Run(t, "helm", "repo", "update", "staged")
	for _, v := range []string{"1.2.9", "1.2.10"} {
		oci := "oci://" + reg + "/searcharr/helm"
		dir := t.TempDir()
		fixture.Run(t, "helm", "pull", "--plain-http", oci, "--version", v, "-d", dir)
		name := "searcharr-" + v + ".tgz"
		downloads, err := filepath.Glob(filepath.Join(dir, "*.tgz"))
		if err != nil || len(downloads) != 1 {
			t.Fatal("expected one OCI chart", downloads, err)
		}
		fixture.Run(t, "cmp", filepath.Join(site, name), downloads[0])
		for _, chart := range []string{"staged/searcharr", filepath.Join(site, name), oci} {
			fixture.Run(t, "helm", "install", "searcharr", chart, "--plain-http", "--version", v, "--wait", "--timeout", "3m", "--set-string", "image.repository="+reg+"/searcharr,image.pullPolicy=Never")
			if id := fixture.Run(t, "kubectl", "exec", "deploy/searcharr", "--", "/searcharr", "--version"); !strings.Contains(id, "searcharr "+v+" (commit "+revision+")") {
				t.Fatal("installed wrong build", id)
			}
			fixture.Run(t, "helm", "uninstall", "searcharr", "--wait")
			fixture.Wait(t, time.Minute, func() bool {
				return fixture.Run(t, "kubectl", "get", "pods", "-l", "app.kubernetes.io/instance=searcharr", "-o", "name") == ""
			})
		}
	}
	t.Setenv("SITE_DIR", site+"-new")
	t.Setenv("FIXTURE_PRIOR", s.URL)
	run("catalog", true)
	hub.Lock()
	hub.files[3] = []byte("corrupt")
	hub.Unlock()
	t.Setenv("SITE_DIR", site+"-broken")
	run("catalog", false)
	if _, e = os.Stat(site + "-broken"); !os.IsNotExist(e) {
		t.Fatal("published incomplete catalog")
	}
	unchanged, _ := os.ReadFile(site + "/index.html")
	if !bytes.Equal(unchanged, data) {
		t.Fatal("replaced good site")
	}
}
