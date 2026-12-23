package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const configType = "application/vnd.cncf.helm.config.v1+json"
const chartType = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"

func command(dir, tool string, args ...string) ([]byte, error) {
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	b, e := cmd.Output()
	if e != nil {
		return nil, fmt.Errorf("%s %s failed: %w", tool, args[0], e)
	}
	return b, nil
}
func metadata(b []byte, v string) ([]byte, error) {
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if !numeric.MatchString(v) || m["name"] != "searcharr" || m["version"] != v || m["appVersion"] != v {
		return nil, fmt.Errorf("chart metadata mismatch for %s", v)
	}
	return json.Marshal(m)
}
func validateChart(path, v string) ([]byte, error) {
	chart, e := command("", "helm", "show", "chart", path)
	if e != nil {
		return nil, e
	}
	config, e := metadata(chart, v)
	if e != nil {
		return nil, e
	}
	rendered, e := command("", "helm", "template", "searcharr", path)
	if e != nil {
		return nil, e
	}
	if !strings.Contains(string(rendered), `image: "`+registry+":"+v+`"`) {
		return nil, fmt.Errorf("wrong chart image for %s", v)
	}
	return config, nil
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
	asset := assets(v)[2]
	path := filepath.Join(out, asset)
	config, e := validateChart(path, v)
	if e != nil {
		return e
	}
	if e = checkLicense(path, license); e != nil {
		return e
	}
	if _, e = command("", "helm", "lint", "--strict", path); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(dir, "config.json"), config, 0644); e != nil {
		return e
	}
	_, e = command(out, "oras", "push", "--oci-layout", "../chart:"+v,
		"--annotation", "org.opencontainers.image.source="+source,
		"--config", "../config.json:"+configType, asset+":"+chartType)
	if e != nil {
		return e
	}
	_, e = verifyChart(dir, v)
	return e
}
func verifyChart(dir, v string) (string, error) {
	layout := filepath.Join(dir, "chart")
	top, e := root(layout)
	if e != nil {
		return "", e
	}
	var m struct {
		Config descriptor
		Layers []descriptor
	}
	if e = loadBlob(layout, top, &m); e != nil {
		return "", e
	}
	if m.Config.MediaType != configType || len(m.Layers) != 1 || m.Layers[0].MediaType != chartType {
		return "", errors.New("invalid Helm media types")
	}
	name := filepath.Join(dir, "files", assets(v)[2])
	b, e := os.ReadFile(name)
	if e != nil {
		return "", e
	}
	layer, e := blob(layout, m.Layers[0].Digest)
	if e != nil {
		return "", e
	}
	if !bytes.Equal(layer, b) {
		return "", errors.New("chart layer differs from release archive")
	}
	config, e := validateChart(name, v)
	if e != nil {
		return "", e
	}
	saved, e := blob(layout, m.Config.Digest)
	if e != nil || !bytes.Equal(saved, config) {
		return "", errors.New("chart config mismatch")
	}
	return top.Digest, nil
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
