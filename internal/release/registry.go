package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

type target struct{ ref, layout, digest string }

func (p publisher) targets(b bundle) []target {
	image := target{p.registry + ":sha-" + b.Revision, filepath.Join(p.dir, "image"), b.Image}
	if b.Version == "dev" {
		return []target{image}
	}
	image.ref = p.registry + ":" + b.Version
	tag := image
	tag.ref = p.registry + ":v" + b.Version
	chart := target{p.registry + "/helm:" + b.Version, filepath.Join(p.dir, "chart"), b.Chart}
	return []target{image, tag, chart}
}
func (p publisher) resolve(ref string) (string, error) {
	args := []string{"resolve", ref}
	if p.local {
		args = append(args, "--plain-http")
	}
	out, e := exec.Command("oras", args...).Output()
	if e != nil {
		var ex *exec.ExitError
		if errors.As(e, &ex) {
			msg := strings.TrimSpace(string(ex.Stderr))
			if strings.HasSuffix(msg, ": not found") || strings.Contains(msg, "404 Not Found") {
				return "", nil
			}
		}
		return "", fmt.Errorf("unable to inspect %s: %w", ref, e)
	}
	return strings.TrimSpace(string(out)), nil
}
func (p publisher) copy(t target) error {
	args := []string{"cp", "--from-oci-layout", t.layout + "@" + t.digest, t.ref}
	if p.local {
		args = append(args, "--to-plain-http")
	}
	_, err := command("", "oras", args...)
	got, e := p.resolve(t.ref)
	if e == nil && got == t.digest {
		return nil
	}
	return errors.Join(err, e, fmt.Errorf("could not confirm %s at %s", t.ref, t.digest))
}
