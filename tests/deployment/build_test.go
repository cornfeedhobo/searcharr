//go:build e2e

package deployment

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
)

func TestNativeBuild(t *testing.T) {
	dir := fixture.Candidate(t)
	binary := filepath.Join(dir, "fs", "linux_"+runtime.GOARCH, "searcharr")
	image := fixture.Image(t)
	for _, container := range []bool{false, true} {
		name := "binary"
		if container {
			name = "image"
		}
		t.Run(name, func(t *testing.T) {
			db := fixture.Postgres(t)
			want := fixture.Identity()
			cmd := exec.Command(binary, "--version")
			cmd.Env = []string{}
			if container {
				cmd = exec.Command("docker", "run", "--platform", "linux/"+runtime.GOARCH, "--rm", "--network=none", image, "--version")
			}
			if out, e := cmd.CombinedOutput(); e != nil || strings.TrimSpace(string(out)) != want {
				t.Fatal(e, string(out))
			}
			upstream := httptest.NewTLSServer(fakearr.New(t, "Radarr"))
			defer upstream.Close()
			ca := filepath.Join(t.TempDir(), "ca.pem")
			if e := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: upstream.Certificate().Raw}), 0644); e != nil {
				t.Fatal(e)
			}
			env := []string{"SSL_CERT_FILE=" + ca, "DATABASE_URL=" + db, "AUTH_PASSWORD=synthetic-login", "TZ=Pacific/Auckland"}
			cmd = exec.Command(binary)
			if container {
				cmd = exec.Command("docker", "run", "--platform", "linux/"+runtime.GOARCH, "--rm", "--network=host", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "-e", "DATABASE_URL", "-e", "AUTH_PASSWORD", "-e", "TZ", "-e", "SSL_CERT_FILE", "-v", ca+":"+ca+":ro", image)
			}
			cmd.Env = append(os.Environ(), env...)
			cmd.Dir = t.TempDir()
			if e := cmd.Start(); e != nil {
				t.Fatal(e)
			}
			defer func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() }()
			base := "http://127.0.0.1:8000"
			fixture.Wait(t, 30*time.Second, func() bool {
				r, e := http.Get(base + "/api/health")
				if e != nil {
					return false
				}
				defer r.Body.Close()
				var h struct{ Version string }
				return r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&h) == nil && h.Version == strings.Fields(want)[1]
			})
			testTLS(t, base, upstream.URL)
			ctx, stop := chromedp.NewContext(t.Context(),
				chromedp.WithAllocatorOptions(chromedp.ExecPath(os.Getenv("CHROME_BIN"))))
			defer stop()
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			for _, a := range []chromedp.Action[chromedp.Void]{chromedp.Navigate(base + "/"), chromedp.SendKeys("#password", "synthetic-login"), chromedp.Click("#login"), chromedp.WaitVisible("#dashboard")} {
				if _, e := chromedp.Run(ctx, a); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

func testTLS(t *testing.T, base, upstream string) {
	jar, _ := cookiejar.New(nil)
	c := http.Client{Jar: jar, Timeout: 10 * time.Second}
	req := func(method, path, ctype, body string, want int) {
		r, e := http.NewRequest(method, base+path, strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Content-Type", ctype)
		r.Header.Set("Origin", base)
		res, e := c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", path, res.StatusCode, want)
		}
	}
	req("POST", "/login", "application/x-www-form-urlencoded", "username=admin&password=synthetic-login", 200)
	for i, addr := range []string{upstream, strings.Replace(upstream, "127.0.0.1", "localhost", 1)} {
		req("POST", "/api/instances", "application/json", fmt.Sprintf(`{"name":"fake%d","url":%q,"api_key":"synthetic","type":"radarr","enabled":false}`, i, addr), 201)
		req("GET", fmt.Sprintf("/api/instances/%d/test", i+1), "", "", []int{200, 503}[i])
	}
}
