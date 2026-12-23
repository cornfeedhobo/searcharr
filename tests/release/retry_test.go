//go:build e2e

package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"go.yaml.in/yaml/v3"
)

func TestMissingRunArtifact(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(fixture.Root(), ".github/actions/restore/action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct{ Steps []struct{ Run string } }
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	const stub = `gh() { if [[ "$*" == *"/jobs?"* ]]; then echo "$JOBS"; else echo '{"total_count":0,"artifacts":[]}'; fi; }
`
	for _, tc := range []struct {
		prior, first string
		ok           bool
	}{
		{"skipped", "true", true},
		{"skipped", "false", false},
		{"failure", "true", false},
		{"cancelled", "true", false},
		{"success", "true", false},
	} {
		cmd := exec.Command("bash", "-c", stub+action.Runs.Steps[0].Run)
		cmd.Dir = t.TempDir()
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GITHUB_REPOSITORY=example/test", "GITHUB_RUN_ID=42",
			"GITHUB_RUN_ATTEMPT=2", "NAME=state", "FIRST_UPLOAD=" + tc.first,
			`JOBS={"jobs":[{"name":"registry","run_attempt":1,"conclusion":"` + tc.prior + `"},{"name":"registry","run_attempt":2,"conclusion":null}]}`}
		out, err := cmd.CombinedOutput()
		if (err == nil) != tc.ok {
			t.Errorf("prior %s, first %s: %v %s", tc.prior, tc.first, err, out)
		}
	}
}
