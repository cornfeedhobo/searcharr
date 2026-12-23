package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestViews(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{})
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	exec(t, d, `insert into search_history(instance_id,instance_name,skill,status) values(1,'A','search_missing','unverified'),(1,'A','search_missing','pending');
insert into search_history_items(run_id,title,arr_id,item_type,command_status,command_id,cache_key) values(1,'100%_A',1,'movie','unknown',null,'mov:1'),(2,'100xyzA',2,'movie','submitted',3,'mov:2');
insert into searched_items(instance_id,title,item_type,cache_key,history_item_id) values(1,'A','movie','mov:1',1);
insert into checked_search_pauses values(1,'mov:1',1,now());
insert into checked_search_log(instance_id,run_id,mode,skill,cache_key,title,outcome,dry_run_round) values(1,1,'dry_run','search_missing','mov:1','A','would_grab',0)`)
	for _, q := range []string{"%25", "_", "100%25_"} {
		w := a.call("GET", "/history/items?q="+q, nil)
		if w.Code != 200 || w.Header().Get("X-Total-Count") != "1" || !strings.Contains(w.Body.String(), "unknown") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	a.check(t, "GET", "/searched?limit=501", nil, 422)
	v := a.check(t, "DELETE", "/history", nil, 200)
	if v.Int("kept_open") != 1 || number(t, d, "select count(*) from searched_items where history_item_id is null") != 1 || number(t, d, "select count(*) from checked_search_log where run_id is null") != 1 {
		t.Fatal(v)
	}
	a.check(t, "DELETE", "/searched/"+arr.ID(i.ID()), nil, 200)
	if number(t, d, "select count(*) from checked_search_pauses") != 0 {
		t.Fatal("pause left behind")
	}
}
func TestStream(t *testing.T) {
	d := database(t)
	var sec atomic.Int64
	h := web.New(d, web.Config{User: "admin", Password: "test", Now: func() time.Time { return time.Unix(1700000000+sec.Load(), 0) }})
	defer h.Close()
	server := httptest.NewServer(h)
	defer server.Close()
	for _, logout := range []bool{false, true} {
		a := login(t, h)
		r, _ := http.NewRequest("GET", server.URL+"/api/activity/stream", nil)
		r.AddCookie(a.cookie)
		res, e := (&http.Client{Timeout: 5 * time.Second}).Do(r)
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			t.Fatal(res.StatusCode)
		}
		if e = d.Log(t.Context(), 0, "system", "info", "", "entry hidden-secret", "hidden-secret"); e != nil {
			t.Fatal(e)
		}
		if logout {
			exec(t, d, "update app_settings set value='90' where key='token_version'")
		} else {
			sec.Add(28800)
		}
		data, e := io.ReadAll(res.Body)
		res.Body.Close()
		if e != nil || strings.Contains(string(data), "hidden-secret") {
			t.Fatal(e, string(data))
		}
	}
}
func TestSlowViewerAndRetention(t *testing.T) {
	d := database(t)
	ctx := t.Context()
	d.MaxLogs = 3
	slow, stop := d.Subscribe(false)
	defer stop()
	fast, done := d.Subscribe(true)
	defer done()
	for i := range 502 {
		level := "info"
		if i == 0 {
			level = "debug"
		}
		if e := d.Log(ctx, 0, "system", level, "", "event"); e != nil {
			t.Fatal(e)
		}
		select {
		case <-fast:
		case <-time.After(time.Second):
			t.Fatal("blocked viewer")
		}
	}
	if len(slow) != 500 || number(t, d, "select count(*) from activity_log") != 3 {
		t.Fatal("unbounded log")
	}
}
