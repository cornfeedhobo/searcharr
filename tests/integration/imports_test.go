package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestManual(t *testing.T) {
	for _, action := range []string{"discard", "import"} {
		t.Run(action, func(t *testing.T) {
			d := database(t)
			s := fakearr.New(t, "Radarr")
			library(t, d, s, arr.Object{})
			now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
			var elapsed atomic.Int64
			config := web.Config{User: "admin", Password: "test", Now: func() time.Time { return now.Add(time.Duration(elapsed.Load()) * time.Second) }}
			h := web.New(d, config)
			defer h.Close()
			a := login(t, h)
			rows := []arr.Object{{"downloadId": "A", "trackedDownloadState": "importBlocked", "id": 7, "title": "Title", "movieId": 1}}
			s.Set("GET /queue", arr.Object{"totalRecords": 1, "records": rows})
			s.Set("GET /queue/details", rows)
			proposal := []arr.Object{{"movie": arr.Object{"id": 1, "title": "Title"}, "size": 55000000, "path": "/one.mkv", "quality": arr.Object{"quality": arr.Object{"id": 1}}}}
			s.Set("GET /manualimport", proposal)
			review := func() arr.Object {
				list := a.check(t, "GET", "/imports", nil, 200)
				if len(list.Rows("instances")) != 1 {
					t.Fatal(list)
				}
				items := list.Rows("instances")[0].Rows("downloads")
				if len(items) != 1 {
					t.Fatal(list)
				}
				p := a.check(t, "GET", "/imports/1/proposal?download_id=A", nil, 200)
				return arr.Object{"download_id": "A", "confirmation_token": items[0]["confirmation_token"], "proposal_key": p["proposal_key"]}
			}
			path := "/imports/1/" + action
			route := "DELETE /queue/7"
			if action == "import" {
				route = "POST /command"
			}
			s.Set(route, arr.Object{"id": 10})
			first, second := review(), review()
			if action == "import" {
				proposal[0]["path"] = "/changed.mkv"
				s.Set("GET /manualimport", proposal)
				a.check(t, "POST", path, first, 409)
				proposal[0]["path"] = "/one.mkv"
				s.Set("GET /manualimport", proposal)
			}
			s.Set("GET /command", []arr.Object{{"name": "ManualImport", "status": "started", "body": arr.Object{"files": []arr.Object{{"downloadId": "A"}}}}})
			a.check(t, "POST", path, first, 409)
			s.Set("GET /command", []arr.Object{})
			a.check(t, "POST", path, first, 200)
			a.check(t, "POST", path, first, 409)
			a.check(t, "POST", path, second, 409)
			if s.Count(route) != 1 {
				t.Fatal("replay")
			}
			if action == "import" {
				s.Set("GET /command/10", arr.Object{"status": "completed", "queued": "2026-12-23T12:00:00Z"})
				status := func(want string) {
					t.Helper()
					if v := a.check(t, "GET", "/imports/1/commands/10", nil, 200); v.String("state") != want {
						t.Fatal(v, want)
					}
				}
				elapsed.Store(99)
				status("confirming")
				elapsed.Store(100)
				status("unconfirmed")
				s.Set("GET /queue/details", []arr.Object{})
				for _, event := range []arr.Object{{"eventType": 3, "downloadId": "B", "date": "2026-12-23T12:00:01Z"}, {"downloadId": "A", "eventType": 3, "date": "2026-12-23T11:59:59Z"}, {"eventType": 3}, {"eventType": "grabbed", "downloadId": "A"}, {"eventType": 3, "downloadId": "A", "date": "bad"}} {
					s.Set("GET /history", arr.Object{"records": []arr.Object{event}})
					status("unknown")
				}
				s.Set("GET /history", arr.Object{"records": []arr.Object{{"eventType": 1}, {"eventType": "downloadFolderImported", "downloadId": "A", "date": "2026-12-23T13:00:00+01:00"}}})
				status("imported")
				s.Set("GET /queue/details", rows)
			}
			old := review()
			elapsed.Add(600)
			a.check(t, "POST", path, old, 409)
			s.Drop(route)
			want := 502
			if action == "import" {
				want = 200
			}
			result := a.check(t, "POST", path, review(), want)
			if result.String("state") != "uncertain" {
				t.Fatal(result)
			}
			elapsed.Add(599)
			for _, act := range []string{"import", "discard"} {
				a.check(t, "POST", "/imports/1/"+act, review(), 409)
			}
			if s.Count(route) != 2 {
				t.Fatal("guard bypass")
			}
			elapsed.Add(1)
			s.Set(route, arr.Object{"id": 11})
			a.check(t, "POST", path, review(), 200)
			old = review()
			a.check(t, "POST", "/instances/1/toggle?enabled=true", nil, 200)
			a.check(t, "POST", path, old, 409)
			old = review()
			h.Close()
			h = web.New(d, config)
			defer h.Close()
			a = login(t, h)
			a.check(t, "POST", path, old, 409)
		})
	}
}
func TestCount(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Sonarr")
	library(t, d, s, arr.Object{})
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	s.Set("GET /queue/status", arr.Object{"errors": false, "warnings": false, "unknownErrors": false, "unknownWarnings": false})
	s.Set("GET /system/status", arr.Object{"startTime": time.Now().Add(-90 * time.Second).Format(time.RFC3339)})
	v := a.check(t, http.MethodGet, "/imports/count", nil, 200)
	if v.Bool("complete") || s.Count("GET /queue") != 0 {
		t.Fatal(v)
	}
}
func TestManualRace(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	library(t, d, s, arr.Object{})
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	list := []arr.Object{{"id": 9, "downloadId": "D", "trackedDownloadState": "importBlocked", "title": "Movie"}}
	s.Set("GET /queue", arr.Object{"records": list, "totalRecords": 1})
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	s.Handle("GET /queue/details", func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Write([]byte(`[{"id":9,"downloadId":"D","trackedDownloadState":"importBlocked","title":"Movie"}]`))
	})
	get := func() arr.Object {
		v := a.check(t, "GET", "/imports", nil, 200)
		return arr.Object{"download_id": "D", "confirmation_token": v.Rows("instances")[0].Rows("downloads")[0]["confirmation_token"]}
	}
	v := get()
	path := "/imports/1/discard"
	done := make(chan int, 1)
	go func() { done <- a.call("POST", path, v).Code }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("did not reach live check")
	}
	a.check(t, "POST", path, v, 409)
	a.check(t, "POST", "/instances/1/toggle?enabled=true", nil, 200)
	close(release)
	if <-done != 409 || s.Count("DELETE /queue/9") != 0 {
		t.Fatal("stale write")
	}
	s.Set("GET /queue/details", list)
	s.Drop("DELETE /queue/9")
	a.check(t, "POST", path, get(), 502)
	next := fakearr.New(t, "Radarr")
	next.Set("GET /queue", arr.Object{"records": list, "totalRecords": 1})
	next.Set("GET /queue/details", list)
	next.Set("GET /command", []arr.Object{{"name": "ManualImport", "id": 18, "status": "completed", "body": arr.Object{"files": []arr.Object{{"downloadId": "D"}}}}})
	a.check(t, "PUT", "/instances/1", arr.Object{"url": next.URL, "type": "radarr", "name": "New", "api_key": "fresh", "confirm_same_library": true}, 200)
	a.check(t, "POST", path, get(), 409)
	if next.Count("DELETE /queue/9") != 0 {
		t.Fatal("guard lost after move")
	}
}
func TestPartialCounts(t *testing.T) {
	d := database(t)
	x, y := fakearr.New(t, "Radarr"), fakearr.New(t, "Radarr")
	library(t, d, x, arr.Object{})
	library(t, d, y, arr.Object{})
	x.Set("GET /queue", arr.Object{"records": []arr.Object{{"id": 2, "downloadId": "D", "trackedDownloadState": "importBlocked"}}, "totalRecords": 1})
	y.Handle("GET /queue", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	v := a.check(t, "GET", "/imports/count", nil, 200)
	if v.Bool("complete") || v.Int("total") != 1 {
		t.Fatal(v)
	}
}
