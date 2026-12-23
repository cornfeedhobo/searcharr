package main

import (
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const pagesURL = "https://cornfeedhobo.github.io/searcharr/"

func ordered(releases map[string]release, prior map[string]string) ([]string, error) {
	for v := range prior {
		if _, ok := releases[v]; !ok {
			return nil, fmt.Errorf("lost prior chart %s", v)
		}
	}
	versions := slices.Collect(maps.Keys(releases))
	if len(versions) == 0 {
		return nil, errors.New("refuse empty catalog")
	}
	sort.Slice(versions, func(i, j int) bool {
		a, b := strings.Split(versions[i], "."), strings.Split(versions[j], ".")
		for k, x := range a {
			if len(x) != len(b[k]) {
				return len(x) > len(b[k])
			}
			if x != b[k] {
				return x > b[k]
			}
		}
		return false
	})
	return versions, nil
}

type chartIndex struct {
	Entries map[string][]struct {
		Name, Version, Digest string
		URLs                  []string `yaml:"urls"`
	}
}

func indexHashes(b []byte) (map[string]string, error) {
	var index chartIndex
	if e := yaml.Unmarshal(b, &index); e != nil {
		return nil, e
	}
	entries := index.Entries["searcharr"]
	if len(entries) == 0 || len(index.Entries) != 1 {
		return nil, errors.New("invalid chart index")
	}
	out := map[string]string{}
	for _, c := range entries {
		if !numeric.MatchString(c.Version) || c.Name != "searcharr" || out[c.Version] != "" || len(c.Digest) != 64 || len(c.URLs) != 1 || c.URLs[0] != assets(c.Version)[2] {
			return nil, fmt.Errorf("invalid index entry %s", c.Version)
		}
		out[c.Version] = c.Digest
	}
	return out, nil
}
func (p publisher) prior() (map[string]string, error) {
	base := pagesURL
	if p.local {
		base = os.Getenv("FIXTURE_PRIOR")
		if base == "" {
			return nil, nil
		}
		u, e := url.Parse(base)
		if e != nil || u.Hostname() != "127.0.0.1" {
			return nil, errors.New("unexpected prior site")
		}
		base += "/"
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Get(base + "index.yaml")
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode == 404 && !p.local {
		// Bootstrap only when GitHub has no successful Pages deployment.
		for page := 1; ; page++ {
			var deployments []struct{ ID int }
			if e = p.gh.json("GET", fmt.Sprintf("/deployments?environment=github-pages&per_page=100&page=%d", page), nil, &deployments); e != nil {
				return nil, e
			}
			for _, d := range deployments {
				var states []struct{ State string }
				if e = p.gh.json("GET", fmt.Sprintf("/deployments/%d/statuses?per_page=100", d.ID), nil, &states); e != nil {
					return nil, e
				}
				for _, s := range states {
					if s.State == "success" || s.State == "inactive" {
						return nil, errors.New("prior Pages index unavailable")
					}
				}
			}
			if len(deployments) < 100 {
				return nil, nil
			}
		}
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("prior index returned %d", res.StatusCode)
	}
	b, e := io.ReadAll(res.Body)
	if e != nil {
		return nil, e
	}
	return indexHashes(b)
}
func (p publisher) retrieve(out, v string, r release, prior string) error {
	name := assets(v)[2]
	files := map[string][]byte{}
	for _, a := range r.Assets {
		if a.Name != name && a.Name != "SHA256SUMS" {
			continue
		}
		if _, seen := files[a.Name]; seen || a.State != "uploaded" {
			return fmt.Errorf("invalid release asset %s", a.Name)
		}
		data, e := p.gh.download(a)
		if e != nil {
			return e
		}
		files[a.Name] = data
	}
	archive := files[name]
	sum := hash(archive)
	if prior != "" && prior != sum {
		return errors.New("chart digest mismatch")
	}
	lines := strings.Split(strings.TrimSuffix(string(files["SHA256SUMS"]), "\n"), "\n")
	if len(archive) == 0 || len(lines) != 3 || lines[2] != sum+"  "+name {
		return errors.New("release checksum mismatch")
	}
	path := filepath.Join(out, name)
	if e := os.WriteFile(path, archive, 0644); e != nil {
		return e
	}
	_, err := validateChart(path, v)
	return err
}
func (p publisher) catalog(dest string) error {
	if os.Getenv("GITHUB_REPOSITORY") != repo {
		return errors.New("untrusted repository")
	}
	switch os.Getenv("GITHUB_EVENT_NAME") {
	case "workflow_dispatch":
		if os.Getenv("GITHUB_REF") != "refs/heads/main" {
			return errors.New("catalog dispatch requires main")
		}
	case "push":
		lane, e := eventLane()
		if e != nil || lane != "release" {
			return errors.New("expected release event")
		}
	default:
		return errors.New("invalid catalog event")
	}
	prior, e := p.prior()
	if e != nil {
		return e
	}
	releases, e := p.gh.list()
	if e != nil {
		return e
	}
	byVersion := map[string]release{}
	for _, r := range releases {
		v, ok := strings.CutPrefix(r.Tag, "v")
		if r.Draft || !ok || !numeric.MatchString(v) {
			continue
		}
		if _, dup := byVersion[v]; dup || r.Prerelease || r.Name != "Searcharr "+r.Tag {
			return fmt.Errorf("invalid release %s", v)
		}
		byVersion[v] = r
	}
	if os.Getenv("GITHUB_EVENT_NAME") == "push" {
		v := strings.TrimPrefix(os.Getenv("GITHUB_REF"), "refs/tags/v")
		if _, ok := byVersion[v]; !ok {
			return fmt.Errorf("missing published release for chart %s", v)
		}
	}
	versions, e := ordered(byVersion, prior)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return e
	}
	dir, e := os.MkdirTemp(filepath.Dir(dest), ".candidate-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	for _, v := range versions {
		if e = p.retrieve(dir, v, byVersion[v], prior[v]); e != nil {
			return fmt.Errorf("chart %s: %w", v, e)
		}
	}
	if e = site(dir, versions); e != nil {
		return e
	}
	return os.Rename(dir, dest)
}
