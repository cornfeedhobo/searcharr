package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"github.com/jackc/pgx/v5"
	"testing"
	"time"
)

func TestIsolation(t *testing.T) {
	dsn := testdb.New(t)
	c, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(t.Context())
	var name string
	if err = c.QueryRow(t.Context(), "select current_schema()").Scan(&name); err != nil || name == "public" {
		t.Fatal("schema isolation failed", err)
	}
}

func TestRestartAtRepeatedHour(t *testing.T) {
	ctx := t.Context()
	dsn := testdb.New(t)
	d, e := store.Open(ctx, dsn, "")
	if e != nil {
		t.Fatal(e)
	}
	i := library(t, d, fakearr.New(t, "Radarr"), arr.Object{"retry_hours": 1})
	first := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC)
	exec(t, d, "insert into searched_items(instance_id,cache_key,title,item_type,searched_at) values($1,'mov:1','Test','movie',$2)", i.ID(), first)
	d.Close()
	d, e = store.Open(ctx, dsn, "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	zone, e := time.LoadLocation("America/Chicago")
	if e != nil {
		t.Fatal(e)
	}
	for _, age := range []time.Duration{time.Hour - time.Second, time.Hour} {
		if err := d.Prune(ctx, first.Add(age).In(zone), 0); err != nil {
			t.Fatal(err)
		}
		if (number(t, d, "select count(*) from searched_items") == 1) != (age < time.Hour) {
			t.Fatal("elapsed retry deadline", age)
		}
	}
}

func TestDecisionAtomicity(t *testing.T) {
	d := database(t)
	ctx := t.Context()
	i := library(t, d, fakearr.New(t, "Radarr"), arr.Object{})
	run, e := d.BeginRun(ctx, i, "search_upgrades", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	r := store.Result{Instance: i.ID(), Run: run, Target: 1, Title: "Movie", Kind: "movie", Key: "upg:1", At: time.Now(), Block: true, Grab: true, Status: "grabbed", Decision: &store.Decision{Settings: "0123456789abcdef", Mode: "active", Skill: "search_upgrades", Outcome: "grabbed"}}
	for _, table := range []string{"search_history_items", "searched_items"} {
		exec(t, d, "alter table "+table+" add constraint stop_insert check(false)")
		if d.Record(ctx, r) == nil {
			t.Fatal("expected insert failure")
		}
		exec(t, d, "alter table "+table+" drop constraint stop_insert")
		for _, name := range []string{"checked_search_log", "search_history_items", "searched_items"} {
			if number(t, d, "select count(*) from "+name) != 0 {
				t.Fatal("partial write", name)
			}
		}
	}
	if e = d.Record(ctx, r); e != nil {
		t.Fatal(e)
	}
	if number(t, d, "select count(*) from checked_search_log l join search_history_items i using(run_id) join searched_items s on s.history_item_id=i.id") != 1 {
		t.Fatal("missing decision")
	}
}
