//go:build e2e

package fixture

import (
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func Cluster(t *testing.T, image string) string {
	t.Helper()
	dir := t.TempDir()
	name := "searcharr-" + strings.ToLower(rand.Text())[:10]
	t.Setenv("KUBECONFIG", filepath.Join(dir, "kubeconfig"))
	t.Setenv("HELM_KUBECONTEXT", "kind-"+name)
	args := []string{"create", "cluster", "--name", name, "--kubeconfig", os.Getenv("KUBECONFIG"), "--wait", "2m"}
	if node := os.Getenv("KIND_NODE_IMAGE"); node != "" {
		args = append(args, "--image", node)
	}
	t.Cleanup(func() { exec.Command("kind", "delete", "cluster", "--name", name).Run() })
	Run(t, "kind", args...)
	for _, ref := range []string{image, "postgres:17-alpine"} {
		Load(t, name, ref)
	}
	Run(t, "kubectl", "run", "db", "--image=postgres:17-alpine", "--image-pull-policy=Never", "--env=POSTGRES_PASSWORD=synthetic", "--env=POSTGRES_DB=searcharr_test")
	Run(t, "kubectl", "wait", "--for=condition=Ready", "pod/db", "--timeout=120s")
	Run(t, "kubectl", "expose", "pod", "db", "--port=5432")
	return name
}
func Secret(t *testing.T, ns, key string) {
	t.Helper()
	Run(t, "kubectl", "-n", ns, "create", "secret", "generic", "searcharr", "--from-literal=AUTH_PASSWORD=synthetic-login", "--from-literal=DATABASE_URL=postgres://postgres:synthetic@db.default.svc/searcharr_test?sslmode=disable", "--from-literal=SECRET_KEY="+key)
}

func Load(t *testing.T, name, ref string) {
	t.Helper()
	dir := t.TempDir()
	if exec.Command("docker", "image", "inspect", ref).Run() != nil {
		Run(t, "docker", "pull", ref)
	}
	archive := filepath.Join(dir, "image.tar")
	Run(t, "docker", "save", "--platform", "linux/"+runtime.GOARCH, "-o", archive, ref)
	Run(t, "kind", "load", "image-archive", "--name", name, archive)
}
