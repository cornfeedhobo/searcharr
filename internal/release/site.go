package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func site(dir string, versions []string) error {
	if _, e := command("", "helm", "repo", "index", dir); e != nil {
		return e
	}
	index, e := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if e != nil {
		return e
	}
	sums, e := indexHashes(index)
	if e != nil {
		return e
	}
	if len(sums) != len(versions) {
		return errors.New("incomplete generated index")
	}
	tpl, e := template.ParseFiles(".github/helm/index.html")
	if e != nil {
		return e
	}
	var page bytes.Buffer
	if e = tpl.Execute(&page, versions); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(dir, "index.html"), page.Bytes(), 0644); e != nil {
		return e
	}

	kube := os.Getenv("CATALOG_KUBECONFIG")
	if kube == "" {
		return errors.New("an isolated CATALOG_KUBECONFIG is required")
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	work, e := os.MkdirTemp("", "helm-check-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(work)
	helm := func(args ...string) (string, error) {
		cmd := exec.Command("helm", args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(), "HELM_REPOSITORY_CONFIG="+work+"/repos.yaml", "HELM_REPOSITORY_CACHE="+work+"/cache", "KUBECONFIG="+kube)
		b, e := cmd.Output()
		if e != nil {
			return "", fmt.Errorf("staged helm %s: %w", args[0], e)
		}
		return string(b), nil
	}
	if _, e = helm("repo", "add", "staged", server.URL); e != nil {
		return e
	}
	results, e := helm("search", "repo", "staged/searcharr", "--versions")
	if e != nil {
		return e
	}
	public, _ := url.Parse(pagesURL + "index.yaml")
	for _, v := range versions {
		name := assets(v)[2]
		u, e := public.Parse(name)
		if e != nil || u.String() != pagesURL+name || !strings.Contains(page.String(), `href="`+name+`"`) || !strings.Contains(results, v) {
			return fmt.Errorf("missing link or search result for %s", v)
		}
		if _, e = helm("pull", "staged/searcharr", "--version", v); e != nil {
			return fmt.Errorf("%s: %w", v, e)
		}
		data, e := os.ReadFile(filepath.Join(work, name))
		if e != nil || hash(data) != sums[v] {
			return fmt.Errorf("incorrect staged archive %s", v)
		}
		if _, e = helm("install", "searcharr", "staged/searcharr", "--version", v, "--dry-run=server"); e != nil {
			return fmt.Errorf("%s: %w", v, e)
		}
	}
	return nil
}
