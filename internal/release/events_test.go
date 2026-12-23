package main

import "testing"

func TestEvents(t *testing.T) {
	for _, c := range []struct {
		event, repository, ref string
		created, deleted       bool
		want                   string
	}{
		{"push", repo, "refs/heads/main", false, false, "main"},
		{"push", repo, "refs/heads/v1.2.3", false, false, "check"},
		{"push", repo, "refs/tags/v1.2.3", true, false, "release"},
		{"push", repo, "refs/tags/v0.0.0", true, false, "release"},
		{"push", repo, "refs/tags/v1.2.3", false, false, "error"},
		{"push", repo, "refs/tags/v1.2.3", false, true, "check"},
		{"push", repo, "refs/heads/main", false, true, "check"},
		{"push", repo, "refs/tags/backup", true, false, "check"},
		{"push", "fork", "refs/heads/main", false, false, "check"},
		{"pull_request", repo, "refs/heads/main", false, false, "check"},
		{"workflow_dispatch", repo, "refs/heads/main", false, false, "check"},
	} {
		got, e := classify(c.event, c.repository, c.ref, c.created, c.deleted)
		if e != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%v: %q", c, got)
		}
	}
	for _, v := range []string{"v01.1.1", "v1.2.03", "v1.0", "v1.2.3-rc1", "v1.2.3+meta", "v.7", "v1.0.3\n"} {
		if _, e := classify("push", repo, "refs/tags/"+v, true, false); e == nil {
			t.Error(v)
		}
	}
}
