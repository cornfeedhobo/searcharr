package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/search"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func library(t *testing.T, d *store.DB, s *fakearr.Server, v arr.Object) store.Instance {
	t.Helper()
	v["name"] = "Cinema"
	v["api_key"] = "private-key"
	v["type"] = "radarr"
	v["url"] = s.URL
	v["seconds_between_actions"] = 0
	i, e := d.Save(t.Context(), 0, v, false)
	if e != nil {
		t.Fatal(e)
	}
	return i
}
func exec(t *testing.T, d *store.DB, q string, args ...any) {
	t.Helper()
	if _, e := d.Exec(t.Context(), q, args...); e != nil {
		t.Fatal(e)
	}
}
func number(t *testing.T, d *store.DB, q string) int {
	t.Helper()
	var n int
	if e := d.QueryRow(t.Context(), q).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func runJob(t *testing.T, m *search.Manager, i store.Instance, job string, force bool) {
	t.Helper()
	if code := m.Trigger(i.ID(), job, force); code != 200 {
		t.Fatal(code)
	}
	until := time.Now().Add(10 * time.Second)
	for m.Busy(i.ID(), job) {
		if time.Now().After(until) {
			t.Fatal("job stuck")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func TestLostAndRecovery(t *testing.T) {
	dsn := testdb.New(t)
	d, err := store.Open(t.Context(), dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { d.Close() }()
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{"rate_cap": 1})
	s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 2, "title": "Test"}}, "totalRecords": 1})
	s.Drop("POST /command")
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	exec(t, d, "alter table searched_items add constraint reject check(false)")
	runJob(t, m, i, "search_missing", true)
	exec(t, d, "alter table searched_items drop constraint reject")
	runJob(t, m, i, "search_missing", false)
	runJob(t, m, i, "search_missing", true)
	if s.Count("POST /command") != 1 || number(t, d, "select count(*) from search_history_items where command_status='unknown'") != 1 || number(t, d, "select count(*) from searched_items") != 1 {
		t.Fatal("lost command repeated or missing", s.Count("POST /command"))
	}
	m.Close()
	d.Close()
	restarted, err := store.Open(t.Context(), dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	d = restarted
	if err = d.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Clear(t.Context(), "history", 0); err != nil {
		t.Fatal(err)
	}
	m = search.New(d, time.UTC, time.Now)
	defer m.Close()
	runJob(t, m, i, "search_missing", false)
	if s.Count("POST /command") != 1 || number(t, d, "select count(*) from searched_items where history_item_id is null") != 1 {
		t.Fatal("lost block on restart or clear")
	}
	runJob(t, m, i, "search_missing", true)
	if s.Count("POST /command") != 2 {
		t.Fatal("forced retry after rate reset")
	}
}
func TestRecoveryAndRotation(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{})
	exec(t, d, "insert into search_history(instance_id,instance_name,skill,wanted_count) values(1,'X','search_missing',120),(1,'X','search_missing',5),(1,'X','search_missing',5);insert into search_history_items(run_id,title,item_type,command_id,command_status) select 1,'A','movie',g,'submitted' from generate_series(1,120) g;insert into search_history_items(run_id,title,item_type,command_id,command_status) values(3,'B','movie',200,'completed')")
	for range 2 {
		if err := d.Recover(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if number(t, d, "select count(*) from search_history where (status='success' and verified_count=1 and triggered_count=1 and wanted_count=5) or (status='error' and wanted_count=5) or status='pending'") != 3 {
		t.Fatal("recovery")
	}
	for id := 1; id <= 120; id++ {
		route := "GET /command/" + strconv.Itoa(id)
		if id <= 50 {
			s.Handle(route, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
		} else {
			s.Set(route, arr.Object{"status": "completed"})
		}
	}
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	for range 3 {
		runJob(t, m, i, "verify_commands", true)
	}
	if number(t, d, "select count(*) from search_history_items where command_status='submitted' and last_checked_at is null") != 50 || number(t, d, "select verified_count from search_history where id=1") != 70 {
		t.Fatal("verification starved")
	}
}
func TestOrdinaryResponses(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{"rate_cap": 50})
	s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 2, "title": "Test"}}, "totalRecords": 1})
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	exec(t, d, "alter table search_history add constraint zero check(wanted_count=0)")
	runJob(t, m, i, "search_missing", true)
	if s.Count("POST /command") != 0 {
		t.Fatal("sent before persistence")
	}
	exec(t, d, "alter table search_history drop constraint zero")
	for j, tc := range []struct {
		code         int
		body, status string
		trig, blocks int
	}{{200, "{}", "expired", 1, 0}, {400, "", "failed", 0, 0}, {200, "[]", "unknown", 0, 1}, {200, "{", "unknown", 0, 1}, {204, "", "unknown", 0, 1}, {503, "", "unknown", 0, 1}, {200, `{"id":8}`, "submitted", 1, 1}} {
		exec(t, d, "delete from searched_items")
		s.Handle("POST /command", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code); w.Write([]byte(tc.body)) })
		runJob(t, m, i, "search_missing", true)
		var status string
		var trig int
		if e := d.QueryRow(t.Context(), "select command_status,triggered_count from search_history_items x join search_history h on h.id=x.run_id order by x.id desc limit 1").Scan(&status, &trig); e != nil || status != tc.status || trig != tc.trig || number(t, d, "select count(*) from searched_items") != tc.blocks || s.Count("POST /command") != j+1 {
			t.Fatal(j, status, trig, e)
		}
	}
	other := fakearr.New(t, "Radarr")
	other.Set("GET /command/8", arr.Object{"status": "failed"})
	moved, e := d.Save(t.Context(), i.ID(), arr.Object{"url": other.URL, "api_key": "new", "confirm_same_library": true}, true)
	if e != nil {
		t.Fatal(e)
	}
	m.Reload(moved)
	other.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 2, "title": "Test"}}, "totalRecords": 1})
	other.Set("POST /command", arr.Object{"id": 9})
	runJob(t, m, moved, "search_missing", true)
	other.Handle("GET /command/9", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	exec(t, d, "update search_history_items set created_at=now()-interval '25 hours' where command_id=9")
	runJob(t, m, moved, "verify_commands", true)
	if s.Count("GET /command/8") != 0 || other.Count("GET /command/8") != 1 || number(t, d, "select count(*) from searched_items s join search_history_items h on h.id=s.history_item_id where h.command_id=9 and h.last_checked_at is null") != 1 {
		t.Fatal("ownership or move")
	}
	other.Set("GET /command/9", arr.Object{"status": "completed"})
	runJob(t, m, moved, "verify_commands", true)
	if number(t, d, "select count(*) from search_history_items where command_status='completed'") != 1 {
		t.Fatal("did not settle")
	}
}
func TestReservation(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{"rate_cap": 1})
	entered, release := make(chan bool, 1), make(chan bool)
	s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 1, "title": "A"}}, "totalRecords": 1})
	s.Set("GET /movie", []arr.Object{{"id": 2, "title": "B", "hasFile": true}})
	s.Handle("POST /command", func(w http.ResponseWriter, r *http.Request) {
		entered <- true
		select {
		case <-release:
			w.Write([]byte(`{"id":7}`))
		case <-r.Context().Done():
		}
	})
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	defer close(release)
	if m.Trigger(i.ID(), "search_missing", true) != 200 {
		t.Fatal()
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
	m.Reload(i)
	if m.Trigger(i.ID(), "search_missing", true) != 409 {
		t.Fatal("duplicate accepted")
	}
	runJob(t, m, i, "search_upgrades", true)
	if s.Count("POST /command") != 1 {
		t.Fatal("cap exceeded")
	}
}
func TestAmbiguousCommit(t *testing.T) {
	d := database(t)
	ctx := t.Context()
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{})
	run, err := d.BeginRun(ctx, i, "search_missing", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := tx.Exec(ctx, "insert into search_history_items(run_id,title,arr_id,item_type,command_status,command_id,cache_key) values($1,'A',1,'movie','submitted',7,'mov:1')", run); e != nil {
		t.Fatal(e)
	}
	if _, e := tx.Exec(ctx, "insert into searched_items(instance_id,title,item_type,cache_key,history_item_id) values(1,'A','movie','mov:1',1)"); e != nil {
		t.Fatal(e)
	}
	if (testdb.LostAck{Tx: tx}).Commit(ctx) == nil {
		t.Fatal("expected lost ack")
	}
	if err = d.Record(ctx, store.Result{Run: run, Target: 1, Instance: i.ID(), Command: 7, Kind: "movie", Status: "submitted", Block: true, Key: "mov:1"}); err != nil || number(t, d, "select count(*) from search_history_items") != 1 {
		t.Fatal("duplicated", err)
	}
}

func TestMoveDuringRun(t *testing.T) {
	d := database(t)
	old, next := fakearr.New(t, "Radarr"), fakearr.New(t, "Radarr")
	i := library(t, d, old, arr.Object{"search_order": "newest_first"})
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	old.Handle("GET /wanted/missing", func(w http.ResponseWriter, r *http.Request) {
		moved, e := d.Save(t.Context(), i.ID(), arr.Object{"confirm_same_library": true, "url": next.URL, "api_key": "replacement"}, true)
		if e != nil {
			t.Error(e)
			w.WriteHeader(500)
			return
		}
		m.Reload(moved)
		w.Write([]byte(`{"records":[{"id":1,"title":"Winter Tide"}],"totalRecords":1}`))
	})
	next.Set("POST /command", arr.Object{"id": 33})
	runJob(t, m, i, "search_missing", true)
	requests := next.Requests("POST /command")
	if len(requests) != 1 || requests[0].Key != "replacement" || old.Count("POST /command") != 0 {
		t.Fatal("stale command destination")
	}
}

func TestMovePendingOnRestart(t *testing.T) {
	ctx := t.Context()
	dsn := testdb.New(t)
	d, e := store.Open(ctx, dsn, "")
	if e != nil {
		t.Fatal(e)
	}
	old, next := fakearr.New(t, "Radarr"), fakearr.New(t, "Radarr")
	i := library(t, d, old, arr.Object{})
	old.Set("GET /wanted/missing", arr.Object{"totalRecords": 1, "records": []arr.Object{{"id": 1, "title": "Winter Tide"}}})
	old.Set("POST /command", arr.Object{"id": 53})
	m := search.New(d, time.UTC, time.Now)
	runJob(t, m, i, "search_missing", true)
	m.Close()
	_, e = d.Save(ctx, i.ID(), arr.Object{"url": next.URL, "api_key": "replacement", "confirm_same_library": true}, true)
	d.Close()
	if e != nil {
		t.Fatal(e)
	}
	d, e = store.Open(ctx, dsn, "")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if e = d.Recover(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = d.Clear(ctx, "history", 0); e != nil {
		t.Fatal(e)
	}
	next.Set("GET /command/53", arr.Object{"status": "completed"})
	m = search.New(d, time.UTC, time.Now)
	defer m.Close()
	runJob(t, m, i, "verify_commands", true)
	calls := next.Requests("GET /command/53")
	if old.Count("GET /command/53") != 0 || len(calls) != 1 || calls[0].Key != "replacement" || number(t, d, "select count(*) from searched_items s join search_history_items x on s.history_item_id=x.id where x.command_status='completed'") != 1 {
		t.Fatal("pending command or key did not follow library")
	}
}

func TestInterruptedSelections(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	library(t, d, s, arr.Object{})
	cases := []struct {
		wanted, triggered, verified int
		status                      string
		items                       []string
	}{
		{0, 0, 0, "error", nil}, {5, 0, 0, "error", nil}, {5, 1, 0, "pending", []string{"submitted"}},
		{5, 1, 1, "success", []string{"completed"}}, {5, 2, 1, "pending", []string{"completed", "submitted"}},
		{5, 1, 1, "partial", []string{"completed", "unknown"}}, {5, 0, 0, "failed", []string{"failed"}},
		{5, 1, 0, "unverified", []string{"expired", "unknown"}},
	}
	for n, c := range cases {
		exec(t, d, "insert into search_history(instance_id,instance_name,skill,wanted_count) values(1,'Cinema','search_missing',$1)", c.wanted)
		for j, state := range c.items {
			var id any
			if state == "submitted" || state == "completed" {
				id = 10*n + j + 1
			}
			exec(t, d, "insert into search_history_items(run_id,title,item_type,command_status,command_id) values($1,'Title','movie',$2,$3)", n+1, state, id)
		}
	}
	exec(t, d, "insert into search_history(instance_id,instance_name,skill,status,error_message) values(1,'Cinema','search_missing','error','prior')")
	for range 2 {
		if e := d.Recover(t.Context()); e != nil {
			t.Fatal(e)
		}
		for n, c := range cases {
			var ok bool
			e := d.QueryRow(t.Context(), "select wanted_count=$1 and triggered_count=$2 and verified_count=$3 and status=$4 and finished_at is not null and error_message is not null from search_history where id=$5", c.wanted, c.triggered, c.verified, c.status, n+1).Scan(&ok)
			if e != nil || !ok {
				t.Fatal(n, e)
			}
		}
		if s.Count("POST /command") != 0 || number(t, d, "select count(*) from search_history where error_message='prior' and status='error'") != 1 {
			t.Fatal("replayed command or changed terminal state")
		}
	}
}
func TestRepairAccepted(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{})
	s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 1, "title": "Test"}}, "totalRecords": 1})
	s.Set("POST /command", arr.Object{"id": 99})
	m := search.New(d, time.UTC, time.Now)
	defer m.Close()
	exec(t, d, "alter table searched_items add constraint stop_insert check(false)")
	runJob(t, m, i, "search_missing", false)
	exec(t, d, "alter table searched_items drop constraint stop_insert")
	runJob(t, m, i, "search_missing", false)
	if s.Count("POST /command") != 1 || number(t, d, "select count(*) from search_history where triggered_count=1 and status='error'") != 1 {
		t.Fatal("did not repair accepted command")
	}
}
