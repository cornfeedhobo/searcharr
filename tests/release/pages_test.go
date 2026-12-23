//go:build e2e

package release

import (
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPagesPermissions(t *testing.T) {
	pages := readFlow(t, "helm-pages")
	if _, ok := pages.Jobs["deploy"]; !ok {
		t.Fatal("missing Pages deployment")
	}
	for id, j := range pages.Jobs {
		if j.Permissions["packages"] != "" {
			t.Errorf("unexpected registry access in %s", id)
		}
		for scope, grant := range j.Permissions {
			if grant == "write" && (id != "deploy" || scope != "pages" && scope != "id-token") {
				t.Errorf("unexpected %s in %s", scope, id)
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(fixture.Root(), ".github/workflows/helm-pages.yml"))
	for _, part := range []string{"github.ref == 'refs/heads/main'", "github.repository == 'cornfeedhobo/searcharr'", "workflow_dispatch", "workflow_call", "searcharr-publication", "go run ./internal/release catalog"} {
		if !strings.Contains(string(b), part) {
			t.Error(part)
		}
	}
	if strings.Contains(string(b), "make candidate") || strings.Contains(string(b), "make test") {
		t.Fatal("catalog-only rebuild started build")
	}
}
