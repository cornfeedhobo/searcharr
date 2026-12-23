package main

import (
	"os"
	"strings"
	"testing"
)

func TestPlatforms(t *testing.T) {
	a, b := descriptor{}, descriptor{}
	a.Platform.OS = "linux"
	a.Platform.Architecture = "amd64"
	b.Platform.OS = "linux"
	b.Platform.Architecture = "arm64"
	att := descriptor{}
	att.Platform.OS = "unknown"
	att.Platform.Architecture = "unknown"
	if _, e := platforms([]descriptor{a, b, att}); e != nil {
		t.Fatal(e)
	}
	for _, ds := range [][]descriptor{{a}, {a, b, b}, {a, att}} {
		if _, e := platforms(ds); e == nil {
			t.Error("accepted invalid index")
		}
	}
}
func TestBuildIdentity(t *testing.T) {
	labels := map[string]string{}
	for k, v := range map[string]string{"source": source, "title": "Searcharr", "revision": "rev", "version": "dev"} {
		labels["org.opencontainers.image."+k] = v
	}
	if checkLabels(labels, "dev", "rev") == nil {
		t.Fatal("missing license accepted")
	}
	labels["org.opencontainers.image.licenses"] = "MIT"
	if e := checkLabels(labels, "dev", "rev"); e != nil {
		t.Fatal(e)
	}
	if checkLabels(labels, "dev", "bad") == nil {
		t.Fatal("identity mismatch")
	}
	labels["org.opencontainers.image.licenses"] = "Apache-2.0"
	if checkLabels(labels, "dev", "rev") == nil {
		t.Fatal("incorrect license accepted")
	}
	if checkBinary([]byte("corrupt"), "amd64", "wrong") == nil {
		t.Fatal("invalid executable")
	}
}
func TestChecksums(t *testing.T) {
	t.Chdir(t.TempDir())
	names := assets("1.2.3")
	if len(names) != 3 {
		t.Fatal(names)
	}
	for _, n := range names {
		if err := os.WriteFile(n, []byte(n), 0644); err != nil {
			t.Fatal(err)
		}
	}
	good, e := sums(".", "1.2.3")
	if e != nil {
		t.Fatal(e)
	}
	if e = verifySums(".", "1.2.3", good); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"", good + good, strings.ReplaceAll(good, names[1], names[0]), strings.ReplaceAll(good, names[0], "../"+names[0]), good + "unexpected\n"} {
		if verifySums(".", "1.2.3", bad) == nil {
			t.Fatal("accepted invalid manifest")
		}
	}
	for _, n := range names {
		os.WriteFile(n, []byte("changed"), 0644)
		if verifySums(".", "1.2.3", good) == nil {
			t.Fatal(n)
		}
		os.WriteFile(n, []byte(n), 0644)
	}
}
