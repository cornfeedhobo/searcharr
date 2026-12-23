package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var numeric = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var commitID = regexp.MustCompile("^[0-9a-f]{40}$")

func classify(event, repository, ref string, created, deleted bool) (string, error) {
	if deleted || event != "push" || repository != repo {
		return "check", nil
	}
	if ref == "refs/heads/main" {
		return "main", nil
	}
	v, tag := strings.CutPrefix(ref, "refs/tags/v")
	if !tag {
		return "check", nil
	}
	if !created || !numeric.MatchString(v) {
		return "", errors.New("reject moved or malformed release tag")
	}
	return "release", nil
}
func eventLane() (string, error) {
	b, err := os.ReadFile(os.Getenv("GITHUB_EVENT_PATH"))
	if err != nil {
		return "", err
	}
	var ev struct{ Created, Deleted bool }
	if err = json.Unmarshal(b, &ev); err != nil {
		return "", err
	}
	return classify(os.Getenv("GITHUB_EVENT_NAME"), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_REF"), ev.Created, ev.Deleted)
}
func classifyOutput() error {
	lane, err := eventLane()
	if err != nil {
		return err
	}
	v := "dev"
	if lane == "release" {
		v = strings.TrimPrefix(os.Getenv("GITHUB_REF"), "refs/tags/v")
	}
	fmt.Printf("lane=%s\nversion=%s\n", lane, v)
	return nil
}
