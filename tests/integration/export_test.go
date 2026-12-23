package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"strings"
	"testing"
	"time"
)

func TestExport(t *testing.T) {
	d := database(t)
	library(t, d, fakearr.New(t, "Radarr"), arr.Object{"checked_search": "dry_run"})
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	exec(t, d, `insert into checked_search_log(instance_id,mode,skill,cache_key,title,outcome,dry_run_round) values(1,'dry_run','search_missing','mov:1','=formula','would_grab',1),(1,'active','search_missing','mov:2','B','no_results',null)`)
	for n := 2; n > 0; n-- {
		w := a.call("GET", "/checked-search.csv?current_round=true", nil)
		if w.Code != 200 || strings.Count(w.Body.String(), "\n") != n+1 || n == 2 && !strings.Contains(w.Body.String(), "'=formula") {
			t.Fatal(w.Code, w.Body.String())
		}
		a.check(t, "POST", "/instances/1/checked-search/reset-dry-run", nil, 200)
	}
	w := a.call("GET", "/checked-search?current_round=false", nil)
	if w.Header().Get("X-Total-Count") != "2" {
		t.Fatal("missing rows")
	}
}
func TestSnapshotDuringReset(t *testing.T) {
	d := database(t)
	ctx := t.Context()
	i := library(t, d, fakearr.New(t, "Radarr"), arr.Object{"checked_search": "dry_run"})
	exec(t, d, `insert into checked_search_log(instance_id,mode,skill,cache_key,title,outcome,dry_run_round,created_at) select 1,'dry_run','search_missing','mov:'||g,'Title','would_grab',1,now()-interval '10 days' from generate_series(1,250) g`)
	n := 0
	_, e := d.Read(ctx, store.Filter{View: "checked-search", Current: true}, func(o arr.Object) error {
		n++
		if n == 1 {
			if _, e := d.ResetRound(ctx, i.ID()); e != nil {
				return e
			}
			if e := d.Prune(ctx, time.Now(), 1); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil || n != 250 || number(t, d, "select count(*) from checked_search_log") != 0 {
		t.Fatal(n, e)
	}
}
