//go:build e2e

package release

import (
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type workflow struct {
	Jobs map[string]struct {
		Needs       any
		If          string
		Permissions map[string]string
	}
}

func readFlow(t *testing.T, name string) workflow {
	b, e := os.ReadFile(filepath.Join(fixture.Root(), ".github/workflows", name+".yml"))
	if e != nil {
		t.Fatal(e)
	}
	var flow workflow
	if e = yaml.Unmarshal(b, &flow); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "queue: max") || strings.Contains(string(b), "cancel-in-progress: true") {
		t.Fatal("unsafe serialization")
	}
	return flow
}
func TestWorkflow(t *testing.T) {
	f := readFlow(t, "ci")
	for _, n := range []string{"test", "candidate", "native", "stage", "registry", "release"} {
		if _, ok := f.Jobs[n]; !ok {
			t.Error(n)
		}
	}
	for id, j := range f.Jobs {
		if j.Permissions["packages"] == "write" && id != "registry" {
			t.Error(id)
		}
		if j.Permissions["contents"] == "write" && id != "release" && id != "stage" {
			t.Error(id)
		}
	}
	for _, id := range []string{"stage", "stage-main", "registry", "release"} {
		if !strings.Contains(f.Jobs[id].If, "github.repository ==") {
			t.Error(id, "missing repository gate")
		}
	}
	if !strings.Contains(f.Jobs["stage"].If, "lane == 'release'") || !strings.Contains(f.Jobs["stage-main"].If, "lane == 'main'") {
		t.Error("staging must separate main from release permissions")
	}
	for _, stage := range []string{"stage", "stage-main"} {
		deps, _ := yaml.Marshal(f.Jobs[stage].Needs)
		for _, id := range []string{"native", "test", "candidate"} {
			if !strings.Contains(string(deps), id) {
				t.Error("missing gate", id)
			}
		}
	}
}
