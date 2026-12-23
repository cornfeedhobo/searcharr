package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type publisher struct {
	dir, registry string
	gh            github
	local         bool
}

func destinations(dir string) (publisher, error) {
	p := publisher{dir: dir, registry: registry, gh: github{api: "https://api.github.com/repos/" + repo, uploads: "https://uploads.github.com/repos/" + repo, token: os.Getenv("GH_TOKEN")}}
	api, reg := os.Getenv("FIXTURE_API"), os.Getenv("FIXTURE_REGISTRY")
	if api != "" || reg != "" {
		for _, addr := range []string{api, "http://" + reg} {
			u, e := url.Parse(addr)
			if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.Path != "" {
				return p, errors.New("fixture destinations must both be loopback")
			}
		}
		p.gh = github{api: api, uploads: api}
		p.registry = reg
		p.local = true
	} else if p.gh.token == "" || os.Getenv("GITHUB_ACTIONS") != "true" {
		return p, errors.New("publication requires authenticated Actions job")
	}
	return p, nil
}
func missing(have, want string, readErr error) (bool, error) {
	if readErr != nil {
		return false, readErr
	}
	if have != "" && have != want {
		return false, errors.New("conflicting immutable destination")
	}
	return have == "", nil
}
func promote(rev string, tip func() (string, error), write func() error) (bool, error) {
	current, e := tip()
	if e != nil {
		return false, e
	}
	if current != rev {
		fmt.Println("stale main promotion skipped")
		return false, nil
	}
	if e = write(); e != nil {
		return false, e
	}
	after, e := tip()
	return after != rev, e
}
func (p publisher) publish(action string) error {
	b, e := p.load(action == "stage")
	if e != nil {
		return e
	}
	tip := func() (string, error) { return p.gh.commit(b.Ref) }
	rev, e := tip()
	if e != nil {
		return e
	}
	if b.Chart != "" && rev != b.Revision {
		return errors.New("release tag moved")
	}
	if b.Chart != "" {
		if _, e = p.gh.inspect(b); e != nil {
			return fmt.Errorf("release preflight: %w", e)
		}
	}
	targets := p.targets(b)
	var pending []target
	var conflicts []error
	for _, t := range targets {
		have, e := p.resolve(t.ref)
		need, e := missing(have, t.digest, e)
		if e != nil {
			conflicts = append(conflicts, fmt.Errorf("%s: %w", t.ref, e))
			continue
		}
		if need {
			pending = append(pending, t)
			fmt.Println("pending", t.ref)
		} else {
			fmt.Println("verified", t.ref)
		}
	}
	if len(conflicts) > 0 {
		return errors.Join(conflicts...)
	}
	if action == "stage" {
		return nil
	}
	if action == "release" {
		if len(pending) > 0 || b.Chart == "" {
			return errors.New("release blocked by incomplete registry publication")
		}
		return p.gh.publish(b, p.dir)
	}
	if action != "registry" {
		return errors.New("unexpected publication phase")
	}
	for _, t := range pending {
		if e = p.copy(t); e != nil {
			return fmt.Errorf("registry interrupted at %s, resume remaining destinations with original bundle: %w", t.ref, e)
		}
		fmt.Println("verified", t.ref)
	}
	if b.Chart != "" {
		fmt.Println("registry complete, reconcile GitHub release and Pages")
		return nil
	}
	alias := targets[0]
	alias.ref = strings.Split(alias.ref, "/docker:")[0] + "/docker:latest"
	changed, e := promote(b.Revision, tip, func() error { return p.copy(alias) })
	if changed {
		fmt.Println("main advanced during promotion, reconcile on the next validated main run")
	}
	return e
}
