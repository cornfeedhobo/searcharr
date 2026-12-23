// Command release is used by maintainers and CI, never by the service.
package main

import (
	"errors"
	"fmt"
	"os"
)

const repo = "cornfeedhobo/searcharr"
const source = "https://github.com/" + repo
const registry = "ghcr.io/" + repo

func env(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	dir := env("CANDIDATE", "dist/candidate")
	v, rev := env("VERSION", "dev"), env("REVISION", "unknown")
	if len(args) == 1 && args[0] == "verify" {
		_, err := verifyBuild(dir, v, rev)
		return err
	}
	if len(args) == 1 {
		switch args[0] {
		case "classify":
			return classifyOutput()
		case "package":
			return packageRelease(dir, v)
		case "catalog":
			p, e := destinations(dir)
			if e != nil {
				return e
			}
			return p.catalog(env("SITE_DIR", "dist/site"))
		case "stage", "registry", "release":
			p, e := destinations(dir)
			if e != nil {
				return e
			}
			return p.publish(args[0])
		}
	}
	return errors.New("unknown release action")
}
