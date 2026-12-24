//go:build e2e

package deployment

import (
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func contains(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Errorf("missing %q", p)
		}
	}
}
func TestRender(t *testing.T) {
	run := fixture.Run
	run(t, "helm", "lint", "--strict", "deploy/helm")
	chart := func(name string, args ...string) string {
		return run(t, "helm", append([]string{"template", name, "deploy/helm", "--namespace", "123"}, args...)...)
	}
	base := run(t, "kubectl", "kustomize", "deploy/kustomize")
	local := run(t, "kubectl", "kustomize", "deploy/overlays/local")
	contains(t, local, "namespace: searcharr-demo", "searcharr:local", "Never")
	for _, s := range []string{base, local, chart("searcharr")} {
		contains(t, s, "kind: Deployment", "kind: Service", "Recreate", "readOnlyRootFilesystem: true", "allowPrivilegeEscalation: false", "RuntimeDefault", "runAsNonRoot: true", "65532", "ALL", "automountServiceAccountToken: false", "660", "900", "/api/health", "--healthcheck", "DATABASE_URL", "AUTH_PASSWORD", "SECRET_KEY", "optional: true", "8000")
		contains(t, s, "key: FORWARDED_ALLOW_TOKEN")
		contains(t, s, "name: AUTH_DISABLED", `value: "false"`)
		if strings.Count(s, "kind: ") != 2 || strings.Contains(s, "kind: Secret") {
			t.Fatal("unexpected resources")
		}
	}
	disabled := chart("searcharr", "--set", "config.AUTH_DISABLED=true")
	contains(t, disabled, "name: AUTH_DISABLED\n              value: \"true\"")
	if strings.Contains(disabled, "AUTH_PASSWORD") {
		t.Fatal("disabled login still requires a password")
	}
	for _, s := range []string{base, chart("searcharr")} {
		contains(t, s, "ghcr.io/cornfeedhobo/searcharr:latest")
	}
	for _, p := range [][3]string{{"searcharr", "", "searcharr"}, {"demo", "", "searcharr-demo"}, {"c", "a-b", "custom-a-b-c-a9504b44"}, {"b-c", "a", "custom-a-b-c-a00226e4"}, {"demo", "searcharr-tools", "custom-searcharr-tools-demo-35d2bbdc"}, {"tools-demo-35d2bbdc", "", "searcharr-tools-demo-35d2bbdc"}} {
		s := chart(p[0], "--set-string", "nameOverride="+p[1])
		contains(t, s, "name: "+p[2]+"\n", `namespace: "123"`)
	}
	prefix := strings.Repeat("a", 58)
	a, b := chart("first", "--set", "nameOverride="+prefix), chart("second", "--set", "nameOverride="+prefix)
	name := func(s string) string { return strings.Split(strings.Split(s, "  name: ")[1], "\n")[0] }
	if len(name(a)) != 63 || name(a) == name(b) {
		t.Fatal("truncation")
	}
	pin := "test.invalid/app@sha256:" + strings.Repeat("1", 64)
	s := chart("test", "--set-string", "image.repository="+pin+",image.tag=ignored,existingSecret=private,imagePullSecrets[0].name=reg,service.type=NodePort,resources.requests.cpu=123m,extraEnv[0].name=OTHER,extraEnv[0].value=extra", "--set", "config.HISTORY_RETENTION_DAYS=0,service.port=8443")
	contains(t, s, pin, "private", "reg", "NodePort", "8443", "OTHER", "123m", `value: "0"`)
	if strings.Contains(s, "ignored") {
		t.Fatal("tag defeated digest")
	}
	for _, a := range [][2]string{{"bad.name", "service.port=88"}, {"foo", "nameOverride=-bad"}, {"foo", "nameOverride=Bad"}, {"foo", "image.repository=repo@sha256:1"}, {"foo", "extraEnv[0].name=DATABASE_URL"}, {"foo", "extraEnv[0].name=TZ"}, {"foo", "extraEnv[0].name=X,extraEnv[1].name=X"}} {
		if exec.Command("helm", "template", a[0], filepath.Join(fixture.Root(), "deploy/helm"), "--set", a[1]).Run() == nil {
			t.Errorf("accepted %v", a)
		}
	}
}
