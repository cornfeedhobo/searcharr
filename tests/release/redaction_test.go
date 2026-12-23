//go:build e2e

package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"golang.org/x/crypto/bcrypt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const marker = "sensitive-test-input-002-e2e"

func clean(t *testing.T, name string, data []byte) {
	t.Helper()
	if bytes.Contains(data, []byte(marker)) || bytes.Contains(data, []byte("synthetic-external-key")) {
		t.Fatalf("secret marker found in %s", name)
	}
	base := filepath.Base(name)
	if strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".key") || strings.HasSuffix(base, ".secret.yaml") || strings.HasPrefix(base, "kubeconfig") {
		t.Fatal("unexpected private file", name)
	}
}
func audit(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		clean(t, path, b)
		if filepath.Ext(path) != ".tgz" {
			return nil
		}
		z, e := gzip.NewReader(bytes.NewReader(b))
		if e != nil {
			return e
		}
		defer z.Close()
		tr := tar.NewReader(z)
		for {
			h, e := tr.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			content, e := io.ReadAll(tr)
			if e != nil {
				return e
			}
			clean(t, h.Name, content)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestDistribution(t *testing.T) {
	t.Setenv("AUTH_PASSWORD", marker)
	t.Setenv("SECRET_KEY", marker)
	audit(t, fixture.Candidate(t))
	audit(t, filepath.Join(fixture.Root(), "deploy/helm"))
	clean(t, "values", []byte(fixture.Run(t, "helm", "template", "demo", "deploy/helm")))
	license, err := os.ReadFile(filepath.Join(fixture.Root(), "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		got, err := os.ReadFile(filepath.Join(fixture.Candidate(t), "fs", "linux_"+arch, "usr/share/doc/searcharr/LICENSE"))
		if err != nil || !bytes.Equal(got, license) {
			t.Fatal("missing or incorrect project license on", arch)
		}
	}
}

func TestPrivatePull(t *testing.T) {
	tmp := t.TempDir()
	password, e := bcrypt.GenerateFromPassword([]byte(marker), bcrypt.MinCost)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(tmp+"/htpasswd", []byte("fixture:"+string(password)+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	id := fixture.Run(t, "docker", "run", "-d", "--rm", "-p", "127.0.0.1::5000", "-v", tmp+"/htpasswd:/auth:ro", "-e", "REGISTRY_AUTH=htpasswd", "-e", "REGISTRY_AUTH_HTPASSWD_REALM=fixture", "-e", "REGISTRY_AUTH_HTPASSWD_PATH=/auth", "registry:2")
	t.Cleanup(func() { exec.Command("docker", "stop", id).Run() })
	addr := fixture.Run(t, "docker", "port", id, "5000/tcp")
	config := t.TempDir()
	t.Setenv("DOCKER_CONFIG", config)
	t.Setenv("HELM_REGISTRY_CONFIG", config+"/config.json")
	encoded := base64.StdEncoding.EncodeToString([]byte("fixture:" + marker))
	data := fmt.Sprintf(`{"auths":{"%s":{"auth":"%s"}}}`, addr, encoded)
	if e = os.WriteFile(config+"/config.json", []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	fixture.Wait(t, 15*time.Second, func() bool { return exec.Command("oras", "repo", "ls", "--plain-http", addr).Run() == nil })
	ref := fixture.Pull(t, addr)
	dir := t.TempDir()
	fixture.Run(t, "helm", "package", "deploy/helm", "-d", dir)
	fixture.Run(t, "helm", "push", dir+"/searcharr-0.0.0.tgz", "oci://"+addr+"/private", "--plain-http")
	fixture.Run(t, "helm", "pull", "oci://"+addr+"/private/searcharr", "--plain-http", "--version", "0.0.0", "-d", t.TempDir())
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	if b, e := exec.Command("docker", "pull", ref).CombinedOutput(); e == nil {
		t.Fatal("private pull succeeded without credentials")
	} else {
		clean(t, "denied pull", b)
	}
}
