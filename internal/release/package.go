package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func command(dir, tool string, args ...string) ([]byte, error) {
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	b, e := cmd.Output()
	if e != nil {
		return nil, fmt.Errorf("%s %s failed: %w", tool, args[0], e)
	}
	return b, nil
}
func metadata(b []byte, v string) error {
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		return err
	}
	if !numeric.MatchString(v) || m["name"] != "searcharr" || m["version"] != v || m["appVersion"] != v {
		return fmt.Errorf("chart metadata mismatch for %s", v)
	}
	return nil
}
func validateChart(path, v string) error {
	chart, e := command("", "helm", "show", "chart", path)
	if e != nil {
		return e
	}
	if e = metadata(chart, v); e != nil {
		return e
	}
	rendered, e := command("", "helm", "template", "searcharr", path)
	if e != nil {
		return e
	}
	if !strings.Contains(string(rendered), `image: "`+registry+":"+v+`"`) {
		return fmt.Errorf("wrong chart image for %s", v)
	}
	return nil
}
func checkLicense(path string, license []byte) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	z, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer z.Close()
	tr := tar.NewReader(z)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if h.Name == "searcharr/LICENSE" {
			b, e := io.ReadAll(tr)
			if e != nil || len(license) == 0 || !bytes.Equal(b, license) {
				return errors.New("incorrect chart license")
			}
			return nil
		}
	}
	return errors.New("chart license missing")
}
func packageChart(dir, v string) error {
	if !numeric.MatchString(v) {
		return errors.New("invalid package version")
	}
	tmp, e := os.MkdirTemp("", "searcharr-chart-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	chart := filepath.Join(tmp, "searcharr")
	if e = os.CopyFS(chart, os.DirFS("deploy/helm")); e != nil {
		return e
	}
	license, e := os.ReadFile("LICENSE")
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(chart, "LICENSE"), license, 0644); e != nil {
		return e
	}
	out := filepath.Join(dir, "files")
	if e = os.MkdirAll(out, 0755); e != nil {
		return e
	}
	if _, e = command("", "helm", "package", chart, "--version", v, "--app-version", v, "-d", out); e != nil {
		return e
	}
	path := filepath.Join(out, assets(v)[2])
	if e = validateChart(path, v); e != nil {
		return e
	}
	if e = checkLicense(path, license); e != nil {
		return e
	}
	_, e = command("", "helm", "lint", "--strict", path)
	return e
}
func packageRelease(dir, v string) error {
	if e := packageChart(dir, v); e != nil {
		return e
	}
	files := filepath.Join(dir, "files")
	for i, a := range []string{"amd64", "arm64"} {
		b, e := os.ReadFile(filepath.Join(dir, "fs", "linux_"+a, "searcharr"))
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(files, assets(v)[i]), b, 0755); e != nil {
			return e
		}
	}
	manifest, e := sums(files, v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(files, "SHA256SUMS"), []byte(manifest), 0644); e != nil {
		return e
	}
	return verifySums(files, v, manifest)
}
