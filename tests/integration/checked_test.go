package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/search"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChecked(t *testing.T) {
	for _, test := range []string{"dry_run", "active", "stale", "unmonitored", "missing", "queued", "lost", "refused", "pause", "rollback", "selection"} {
		t.Run(test, func(t *testing.T) {
			d := database(t)
			s := fakearr.New(t, "Radarr")
			mode := "active"
			if test == "dry_run" {
				mode = test
			}
			i := library(t, d, s, arr.Object{"checked_search": mode, "checked_search_settings": arr.Object{"dry_run_max_releases": 2}})
			s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 1, "title": "Blue"}}, "totalRecords": 1})
			movie := arr.Object{"id": 1, "title": "Blue", "qualityProfileId": 3, "year": 2020, "monitored": true, "hasFile": false}
			s.Set("GET /movie/1", movie)
			if test == "pause" {
				s.Set("GET /indexer", []arr.Object{{"enableAutomaticSearch": true, "enableInteractiveSearch": false}})
			}
			s.Set("GET /parse", arr.Object{"movie": movie, "parsedMovieInfo": arr.Object{"year": 2020}})
			var releases []arr.Object
			for _, name := range []string{"wrong", "right", "third"} {
				id := 1
				if name == "wrong" {
					id = 2
				}
				releases = append(releases, arr.Object{"approved": true, "movieId": id, "guid": name, "title": name, "indexerId": 1, "quality": arr.Object{}, "languages": []any{}})
			}
			s.Set("GET /release", releases)
			s.Handle("GET /parse", func(w http.ResponseWriter, r *http.Request) {
				switch test {
				case "stale":
					movie["qualityProfileId"] = 4
				case "unmonitored":
					movie["monitored"] = false
				case "missing":
					delete(movie, "monitored")
				case "queued":
					s.Set("GET /queue/details", []arr.Object{{"movieId": 1, "status": "downloading"}})
				}
				s.Set("GET /movie/1", movie)
				w.Write([]byte(`{"parsedMovieInfo":{"year":2020},"movie":{"id":1}}`))
			})
			s.Set("POST /release", arr.Object{"id": 1})
			if test == "lost" {
				s.Drop("POST /release")
			}
			if test == "refused" {
				s.Handle("POST /release", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(400) })
			}
			if test == "selection" {
				exec(t, d, "alter table search_history add constraint no_select check(wanted_count=0)")
			}
			if test == "rollback" {
				exec(t, d, "alter table searched_items add constraint reject check(false)")
			}
			m := search.New(d, time.UTC, time.Now)
			defer m.Close()
			runJob(t, m, i, "search_missing", true)
			if test == "selection" {
				if s.Count("GET /release") != 0 {
					t.Fatal("searched before storing count")
				}
				return
			}
			if test == "pause" {
				if s.Count("GET /wanted/missing") != 0 {
					t.Fatal("missed preflight")
				}
				return
			}
			if test == "rollback" {
				if number(t, d, "select count(*) from checked_search_log") != 0 || number(t, d, "select count(*) from search_history_items") != 0 {
					t.Fatal("partial decision")
				}
				return
			}
			if test == "dry_run" {
				if number(t, d, "select count(*) from checked_search_log where arr_pick='wrong' and pick='right' and candidates->2->>'verdict'='unchecked'") != 1 {
					t.Fatal("preview choices")
				}
				runJob(t, m, i, "search_missing", true)
				if s.Count("GET /release") != 1 || s.Count("GET /queue/details") != 0 || number(t, d, "select count(*) from search_history_items") != 0 {
					t.Fatal("preview side effects")
				}
			}
			var outcome string
			d.QueryRow(t.Context(), "select outcome from checked_search_log limit 1").Scan(&outcome)
			want := map[string]string{"dry_run": "would_grab", "active": "grabbed", "stale": "changed_meanwhile", "unmonitored": "changed_meanwhile", "missing": "error", "queued": "changed_meanwhile", "lost": "grab_uncertain", "refused": "grab_failed"}[test]
			if outcome != want {
				t.Fatal(outcome, want)
			}
			posts := s.Requests("POST /release")
			if test == "active" || test == "lost" || test == "refused" {
				if len(posts) != 1 || !strings.Contains(string(posts[0].Body), "right") {
					t.Fatal("wrong post")
				}
			} else if len(posts) != 0 {
				t.Fatal("unsafe post")
			}
		})
	}
}

func TestCheckedLimits(t *testing.T) {
	d := database(t)
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	defer h.Close()
	a := login(t, h)
	v := arr.Object{"type": "sonarr", "url": fakearr.New(t, "Sonarr").URL, "api_key": "private-key", "name": "Series", "checked_search": "active", "missing_mode": "season_packs"}
	a.check(t, "POST", "/instances", v, 422)
	v["missing_mode"] = "episode"
	i := a.check(t, "POST", "/instances", v, 201)
	delete(v, "checked_search")
	v["missing_mode"] = "smart"
	a.check(t, "PUT", "/instances/"+arr.ID(i.Int("id")), v, 422)
	v["missing_mode"] = "episode"
	v["checked_search_settings"] = arr.Object{"release_timeout_seconds": 601}
	a.check(t, "PUT", "/instances/"+arr.ID(i.Int("id")), v, 422)
}

func TestPauseAndNoResultsExpiry(t *testing.T) {
	d := database(t)
	s := fakearr.New(t, "Radarr")
	i := library(t, d, s, arr.Object{"checked_search": "active"})
	s.Set("GET /wanted/missing", arr.Object{"records": []arr.Object{{"id": 1, "title": "Blue"}}, "totalRecords": 1})
	s.Set("GET /movie/1", arr.Object{"id": 1, "qualityProfileId": 3, "monitored": true, "hasFile": false})
	s.Set("GET /health", []arr.Object{{"source": "IndexerStatusCheck", "message": "Unavailable: X"}})
	start := time.Now().UTC().Truncate(time.Second)
	var hours atomic.Int64
	now := func() time.Time { return start.Add(time.Duration(hours.Load()) * time.Hour) }
	m := search.New(d, time.UTC, now)
	defer m.Close()
	runJob(t, m, i, "search_missing", true)
	if number(t, d, "select count(*) from checked_search_pauses") != 1 {
		t.Fatal("missing indexer pause")
	}
	s.Set("GET /health", []arr.Object{})
	runJob(t, m, i, "search_missing", true)
	if s.Count("GET /release") != 1 {
		t.Fatal("bypassed pause")
	}
	hours.Store(6)
	runJob(t, m, i, "search_missing", true)
	for _, elapsed := range []int64{167, 168} {
		if err := d.Prune(t.Context(), start.Add(time.Duration(elapsed+6)*time.Hour), 0); err != nil {
			t.Fatal(err)
		}
		if (number(t, d, "select count(*) from searched_items where no_results_at is not null") == 1) != (elapsed < 168) {
			t.Fatal("incorrect empty hold", elapsed)
		}
	}
}
