package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineVersion(t *testing.T) {
	for _, b := range []struct{ v, c string }{{"dev", "unknown"}, {"dev", strings.Repeat("a", 40)}, {"1.2.3", strings.Repeat("b", 40)}} {
		path := filepath.Join(t.TempDir(), "searcharr")
		args := []string{"build", "-o", path}
		if b.c != "unknown" {
			args = append(args, "-ldflags", "-X main.version="+b.v+" -X main.commit="+b.c)
		}
		if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		cmd := exec.Command(path, "--version")
		cmd.Env = []string{}
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "searcharr "+b.v+" (commit "+b.c+")\n" {
			t.Fatal(err, string(out))
		}
	}
}
