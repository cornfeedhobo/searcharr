// Command assets bundles the browser Go binary and its matching standard runtime.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	b, e := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib/wasm/wasm_exec.js"))
	if e != nil {
		log.Fatal(e)
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "0c949f4996f9a89698e4b5c586de32249c3b69b7baadb64d220073cc04acba14" {
		log.Fatal("unexpected wasm_exec.js, check the pinned Go version")
	}
	if e = os.WriteFile("static/wasm_exec.js", b, 0644); e != nil {
		log.Fatal(e)
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "static/app.wasm", "../../cmd/browser")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		log.Fatal(e)
	}
}
