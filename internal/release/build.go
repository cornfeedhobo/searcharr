package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/elf"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type descriptor struct {
	MediaType string
	Digest    string
	Platform  struct{ OS, Architecture string }
}
type index struct{ Manifests []descriptor }

func platforms(ds []descriptor) (map[string]descriptor, error) {
	m := map[string]descriptor{}
	for _, d := range ds {
		p := d.Platform
		if p.OS == "unknown" && p.Architecture == "unknown" {
			continue
		}
		if _, ok := m[p.Architecture]; ok || p.OS != "linux" || p.Architecture != "amd64" && p.Architecture != "arm64" {
			return nil, fmt.Errorf("unexpected platform %s/%s", p.OS, p.Architecture)
		}
		m[p.Architecture] = d
	}
	if len(m) != 2 {
		return nil, errors.New("missing image platform")
	}
	return m, nil
}

func blob(layout, digest string) ([]byte, error) {
	h, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(h) != 64 || strings.ContainsAny(h, "/\\") {
		return nil, errors.New("bad OCI digest")
	}
	b, err := os.ReadFile(filepath.Join(layout, "blobs/sha256", h))
	if err != nil {
		return nil, err
	}
	if hash(b) != h {
		return nil, fmt.Errorf("corrupt OCI blob %s", digest)
	}
	return b, nil
}
func loadBlob(layout string, d descriptor, v any) error {
	b, err := blob(layout, d.Digest)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
func root(layout string) (descriptor, error) {
	b, e := os.ReadFile(filepath.Join(layout, "index.json"))
	if e != nil {
		return descriptor{}, e
	}
	var i index
	if json.Unmarshal(b, &i) != nil || len(i.Manifests) != 1 {
		return descriptor{}, errors.New("expected one layout root")
	}
	return i.Manifests[0], nil
}
func checkLabels(labels map[string]string, v, rev string) error {
	for k, want := range map[string]string{"source": source, "version": v, "revision": rev, "title": "Searcharr", "licenses": "MIT"} {
		if labels["org.opencontainers.image."+k] != want {
			return fmt.Errorf("unexpected image label %s", k)
		}
	}
	return nil
}
func checkBinary(b []byte, arch, digest string) error {
	if hash(b) != digest {
		return fmt.Errorf("image and executable differ on %s", arch)
	}
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil {
		return err
	}
	if f.Machine != map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[arch] || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return fmt.Errorf("wrong architecture %s", arch)
	}
	return nil
}

// The scratch image contains only regular files in independent COPY layers.
func imageFiles(layout string, layers []descriptor) (map[string]string, error) {
	files := map[string]string{}
	for _, d := range layers {
		b, e := blob(layout, d.Digest)
		if e != nil {
			return nil, e
		}
		z, e := gzip.NewReader(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		tr := tar.NewReader(z)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if h.Typeflag == tar.TypeDir {
				continue
			}
			if h.Typeflag != tar.TypeReg || files[h.Name] != "" || strings.HasPrefix(filepath.Base(h.Name), ".wh.") {
				return nil, fmt.Errorf("unexpected layer entry %q", h.Name)
			}
			content, e := io.ReadAll(tr)
			if e != nil {
				return nil, e
			}
			files[h.Name] = hash(content)
		}
		z.Close()
	}
	return files, nil
}
func verifyBuild(dir, v, rev string) (string, error) {
	layout := filepath.Join(dir, "image")
	top, e := root(layout)
	if e != nil {
		return "", e
	}
	var idx index
	if e = loadBlob(layout, top, &idx); e != nil {
		return "", e
	}
	ps, e := platforms(idx.Manifests)
	if e != nil {
		return "", e
	}
	notice, e := os.ReadFile("internal/web/static/NOTICE")
	if e != nil {
		return "", e
	}
	license, e := os.ReadFile("LICENSE")
	if e != nil {
		return "", e
	}
	if len(license) == 0 {
		return "", errors.New("empty project license")
	}
	for arch, d := range ps {
		var m struct {
			Config descriptor
			Layers []descriptor
		}
		if e = loadBlob(layout, d, &m); e != nil {
			return "", e
		}
		var cfg struct {
			OS, Architecture string
			Config           struct {
				Labels map[string]string
				User   string
			}
		}
		if e = loadBlob(layout, m.Config, &cfg); e != nil {
			return "", e
		}
		if cfg.OS != "linux" || cfg.Architecture != arch || cfg.Config.User != "65532:65532" {
			return "", errors.New("unexpected image configuration")
		}
		if e = checkLabels(cfg.Config.Labels, v, rev); e != nil {
			return "", e
		}
		files, e := imageFiles(layout, m.Layers)
		if e != nil {
			return "", e
		}
		if files["usr/share/doc/searcharr/NOTICE"] != hash(notice) || files["etc/ssl/certs/ca-certificates.crt"] == "" {
			return "", errors.New("missing notice or CA roots")
		}
		if files["usr/share/doc/searcharr/LICENSE"] != hash(license) {
			return "", errors.New("missing or incorrect project license")
		}
		binary, e := os.ReadFile(filepath.Join(dir, "fs", "linux_"+arch, "searcharr"))
		if e != nil {
			return "", e
		}
		if e = checkBinary(binary, arch, files["searcharr"]); e != nil {
			return "", e
		}
	}
	return top.Digest, nil
}
