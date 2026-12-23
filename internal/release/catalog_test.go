package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestInventory(t *testing.T) {
	versions, e := ordered(map[string]release{"1.2.9": {}, "1.2.10": {}, "0.0.0": {}}, map[string]string{"1.2.9": "a"})
	if e != nil || !slices.Equal(versions, []string{"1.2.10", "1.2.9", "0.0.0"}) {
		t.Fatal(versions, e)
	}
	if _, e = ordered(map[string]release{"1.2.9": {}}, map[string]string{"1.2.10": "lost"}); e == nil || !strings.Contains(e.Error(), "1.2.10") {
		t.Fatal(e)
	}
	if _, e = ordered(nil, nil); e == nil {
		t.Fatal("accepted empty catalog")
	}
}
func TestCatalogRejectsChangedArchive(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/assets/1" {
			fmt.Fprint(w, "changed")
			return
		}
		fmt.Fprintf(w, "first\nsecond\n%s  searcharr-1.2.3.tgz\n", hash([]byte("original")))
	}))
	defer api.Close()
	p := publisher{gh: github{api: api.URL}}
	r := release{Assets: []asset{{1, "searcharr-1.2.3.tgz", "uploaded"}, {2, "SHA256SUMS", "uploaded"}}}
	if err := p.retrieve(t.TempDir(), "1.2.3", r, ""); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatal("accepted a modified release archive on first publication", err)
	}
}
func TestReleasePagination(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			fmt.Fprint(w, "["+strings.Repeat("{},", 99)+"{}]")
			return
		}
		fmt.Fprint(w, `[{"tag_name":"v0.1.2"}]`)
	}))
	defer api.Close()
	list, e := (github{api: api.URL}).list()
	if e != nil || len(list) != 101 || list[100].Tag != "v0.1.2" {
		t.Fatal(e)
	}
}
