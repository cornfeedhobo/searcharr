package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type github struct{ api, uploads, token string }
type asset struct {
	ID          int
	Name, State string
}
type release struct {
	ID                int
	Tag               string `json:"tag_name"`
	Target            string `json:"target_commitish"`
	Name, Body        string
	Draft, Prerelease bool
	Assets            []asset
}

func (g github) request(method, path string, body []byte, download bool) ([]byte, error) {
	base := g.api
	mime := "application/json"
	if strings.Contains(path, "/assets?") {
		base = g.uploads
		mime = "application/octet-stream"
	}
	req, e := http.NewRequest(method, base+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	req.Header.Set("Content-Type", mime)
	if download {
		req.Header.Set("Accept", "application/octet-stream")
	}
	c := http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if !download || len(via) > 2 || next.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		next.Header.Del("Authorization")
		return nil
	}}
	res, e := c.Do(req)
	if e != nil {
		return nil, errors.New("GitHub request failed")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("GitHub %s %s: %d", method, path, res.StatusCode)
	}
	return io.ReadAll(res.Body)
}
func (g github) json(method, path string, data, out any) error {
	var body []byte
	var e error
	if data != nil {
		body, e = json.Marshal(data)
		if e != nil {
			return e
		}
	}
	b, e := g.request(method, path, body, false)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, out)
}
func (g github) commit(ref string) (string, error) {
	path := "/git/ref/" + strings.TrimPrefix(ref, "refs/")
	for range 8 {
		var result struct{ Object struct{ Type, SHA string } }
		if e := g.json("GET", path, nil, &result); e != nil {
			return "", e
		}
		switch result.Object.Type {
		case "commit":
			return result.Object.SHA, nil
		case "tag":
			path = "/git/tags/" + url.PathEscape(result.Object.SHA)
		default:
			return "", errors.New("invalid source reference")
		}
	}
	return "", errors.New("too many nested tags")
}
func (g github) notes(b bundle) (string, error) {
	impact, e := os.ReadFile(".github/release-notes.md")
	if e != nil {
		return "", e
	}
	var notes struct{ Body string }
	e = g.json("POST", "/releases/generate-notes", map[string]string{"tag_name": "v" + b.Version, "target_commitish": b.Revision}, &notes)
	if e != nil {
		return "", e
	}
	return strings.TrimSpace(string(impact)) + "\n\n" + notes.Body, nil
}
func (g github) list() ([]release, error) {
	var result []release
	for page := 1; ; page++ {
		var batch []release
		if e := g.json("GET", fmt.Sprintf("/releases?per_page=100&page=%d", page), nil, &batch); e != nil {
			return nil, e
		}
		result = append(result, batch...)
		if len(batch) < 100 {
			return result, nil
		}
	}
}
func (g github) download(a asset) ([]byte, error) {
	return g.request("GET", fmt.Sprintf("/releases/assets/%d", a.ID), nil, true)
}
func (g github) inspect(b bundle) (release, error) {
	rs, e := g.list()
	if e != nil {
		return release{}, e
	}
	var found release
	for _, r := range rs {
		if r.Tag != "v"+b.Version {
			continue
		}
		if found.ID != 0 || r.ID == 0 || r.Prerelease || r.Name != "Searcharr "+r.Tag || strings.TrimSpace(r.Body) != strings.TrimSpace(b.Notes) || r.Target != b.Revision {
			return r, errors.New("conflicting release identity or notes")
		}
		found = r
		seen := map[string]bool{}
		for _, a := range r.Assets {
			key := "files/" + a.Name
			if seen[key] || filepath.Base(a.Name) != a.Name || b.Hashes[key] == "" || a.State != "uploaded" {
				return r, fmt.Errorf("conflicting release asset %q", a.Name)
			}
			data, e := g.download(a)
			if e != nil {
				return r, e
			}
			if hash(data) != b.Hashes[key] {
				return r, fmt.Errorf("release checksum mismatch for %s", a.Name)
			}
			seen[key] = true
		}
		if !r.Draft && len(seen) != 4 {
			return r, errors.New("incomplete published release")
		}
	}
	return found, nil
}

func (g github) publish(b bundle, dir string) error {
	r, e := g.inspect(b)
	if e != nil {
		return e
	}
	if r.ID == 0 {
		_, createErr := g.createDraft(b)
		r, e = g.inspect(b)
		if e != nil || r.ID == 0 {
			return errors.Join(createErr, e, errors.New("draft pending"))
		}
	}
	if !r.Draft {
		return nil
	}
	for _, name := range append(assets(b.Version), "SHA256SUMS") {
		if hasAsset(r, name) {
			continue
		}
		data, e := os.ReadFile(filepath.Join(dir, "files", name))
		if e != nil {
			return e
		}
		_, uploadErr := g.request("POST", fmt.Sprintf("/releases/%d/assets?name=%s", r.ID, url.QueryEscape(name)), data, false)
		r, e = g.inspect(b)
		if e != nil || !hasAsset(r, name) {
			return errors.Join(uploadErr, e, fmt.Errorf("pending attachment %s", name))
		}
	}
	if len(r.Assets) != 4 {
		return errors.New("incomplete draft")
	}
	if rev, e := g.commit(b.Ref); e != nil || rev != b.Revision {
		return errors.New("live release ref changed")
	}
	var published release
	patchErr := g.json("PATCH", fmt.Sprintf("/releases/%d", r.ID), map[string]bool{"draft": false}, &published)
	r, e = g.inspect(b)
	if e != nil || r.ID == 0 || r.Draft {
		return errors.Join(patchErr, e, errors.New("release publication pending"))
	}
	fmt.Println("verified GitHub release, catalog refresh pending")
	return nil
}
func hasAsset(r release, name string) bool {
	for _, a := range r.Assets {
		if a.Name == name {
			return true
		}
	}
	return false
}
func (g github) createDraft(b bundle) (release, error) {
	var r release
	e := g.json("POST", "/releases", map[string]any{"tag_name": "v" + b.Version, "target_commitish": b.Revision, "name": "Searcharr v" + b.Version, "body": b.Notes, "draft": true}, &r)
	return r, e
}
