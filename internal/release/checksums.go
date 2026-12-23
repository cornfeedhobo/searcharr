package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func assets(v string) []string {
	name := "searcharr-" + v
	return []string{name + "-linux-amd64", name + "-linux-arm64", name + ".tgz"}
}
func sums(dir, v string) (string, error) {
	var s strings.Builder
	for _, name := range assets(v) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&s, "%s  %s\n", hash(b), name)
	}
	return s.String(), nil
}
func verifySums(dir, v, manifest string) error {
	expected, e := sums(dir, v)
	if e != nil {
		return e
	}
	if expected != manifest {
		return errors.New("SHA256SUMS mismatch")
	}
	return nil
}
