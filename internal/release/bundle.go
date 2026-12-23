package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type bundle struct {
	Run, Ref, Revision, Version, Image, Notes string
	ArtifactID, ArtifactDigest                string
	Hashes                                    map[string]string
}

func inventory(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".env") || strings.Contains(strings.ToLower(d.Name()), "token") {
			return errors.New("unexpected file in release bundle")
		}
		name, e := filepath.Rel(dir, path)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		out[name] = hash(b)
		return nil
	})
	return out, err
}
func verifyInventory(dir string, want map[string]string) error {
	got, e := inventory(dir)
	if e != nil {
		return e
	}
	if !maps.Equal(got, want) {
		return errors.New("original candidate missing or changed")
	}
	return nil
}
func identify(dir, v, rev string) (bundle, error) {
	b := bundle{Run: os.Getenv("GITHUB_RUN_ID"), Ref: os.Getenv("GITHUB_REF"), Revision: rev, Version: v, ArtifactID: os.Getenv("ARTIFACT_ID"), ArtifactDigest: os.Getenv("ARTIFACT_DIGEST")}
	lane, e := eventLane()
	if e != nil || lane == "check" || b.Run == "" || !commitID.MatchString(rev) || rev != os.Getenv("GITHUB_SHA") {
		return b, errors.New("not a trusted publishing event")
	}
	if os.Getenv("FIXTURE_API") == "" && (b.ArtifactID == "" || b.ArtifactDigest == "") {
		return b, errors.New("missing artifact identity")
	}
	if lane == "release" && b.Ref != "refs/tags/v"+v || lane == "main" && v != "dev" {
		return b, errors.New("event/version mismatch")
	}
	b.Image, e = verifyBuild(dir, v, rev)
	if e != nil {
		return b, e
	}
	if lane == "release" {
		if e = validateChart(filepath.Join(dir, "files", assets(v)[2]), v); e != nil {
			return b, e
		}
		files := filepath.Join(dir, "files")
		names, e := os.ReadDir(files)
		if e != nil || len(names) != 4 {
			return b, errors.New("unexpected release file set")
		}
		manifest, e := os.ReadFile(filepath.Join(files, "SHA256SUMS"))
		if e != nil {
			return b, e
		}
		if e = verifySums(files, v, string(manifest)); e != nil {
			return b, e
		}
		for i, a := range []string{"amd64", "arm64"} {
			src, e := os.ReadFile(filepath.Join(dir, "fs", "linux_"+a, "searcharr"))
			if e != nil {
				return b, e
			}
			dst, e := os.ReadFile(filepath.Join(files, assets(v)[i]))
			if e != nil || !bytes.Equal(src, dst) {
				return b, fmt.Errorf("release executable mismatch: %s", a)
			}
		}
	}
	return b, nil
}
func (p publisher) load(stage bool) (bundle, error) {
	b, e := identify(p.dir, env("VERSION", "dev"), os.Getenv("REVISION"))
	if e != nil {
		return b, e
	}
	state := env("RELEASE_STATE", "dist/release-state.json")
	data, e := os.ReadFile(state)
	if e == nil {
		var original bundle
		if e = json.Unmarshal(data, &original); e != nil {
			return b, e
		}
		b.Notes = original.Notes
		b.Hashes = original.Hashes
		encoded, e := json.Marshal(b)
		if e != nil || !bytes.Equal(data, encoded) {
			return b, errors.New("staged release identity mismatch")
		}
		return b, verifyInventory(p.dir, original.Hashes)
	}
	if !os.IsNotExist(e) || !stage {
		return b, errors.New("recover the original release state before publishing")
	}
	if b.Version != "dev" {
		b.Notes, e = p.gh.notes(b)
		if e != nil {
			return b, e
		}
	}
	b.Hashes, e = inventory(p.dir)
	if e != nil {
		return b, e
	}
	data, e = json.Marshal(b)
	if e != nil {
		return b, e
	}
	return b, os.WriteFile(state, data, 0600)
}
