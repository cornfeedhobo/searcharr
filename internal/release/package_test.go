package main

import (
	"os"
	"strings"
	"testing"
)

func TestPackageMetadata(t *testing.T) {
	ok := "name: searcharr\nversion: 1.2.3\nappVersion: 1.2.3\n"
	for _, s := range []string{ok, "", strings.Replace(ok, "searcharr", "other", 1), strings.Replace(ok, "1.2.3", "1.2.4", 1), strings.ReplaceAll(ok, "appVersion: 1.2.3", "appVersion: latest")} {
		if _, e := metadata([]byte(s), "1.2.3"); (e == nil) != (s == ok) {
			t.Error(s, e)
		}
	}
}
func TestBundleContents(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(d+"/file", []byte("original"), 0600)
	hashes, e := inventory(d)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(d+"/file", []byte("changed"), 0600)
	if verifyInventory(d, hashes) == nil {
		t.Fatal("changed staged bytes")
	}
	os.Remove(d + "/file")
	if verifyInventory(d, hashes) == nil {
		t.Fatal("missing recovery input")
	}
	os.WriteFile(d+"/.env", []byte("marker"), 0600)
	if _, e := inventory(d); e == nil {
		t.Fatal("staged private settings")
	}
}
