package checked

import (
	"context"
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"os"
	"slices"
	"testing"
)

func TestMovieRules(t *testing.T) {
	s, ok := Settings(nil)
	if !ok {
		t.Fatal()
	}
	if _, ok = Settings(arr.Object{"year_tolerance": 11}); ok {
		t.Fatal("invalid setting")
	}
	data, e := os.ReadFile("../../tests/testdata/releases/rules.json")
	var cases []arr.Object
	if e != nil || json.Unmarshal(data, &cases) != nil {
		t.Fatal("fixture")
	}
	for _, tc := range cases {
		m := arr.Object{"id": 1, "title": tc.String("movie"), "year": 2020}
		p := arr.Object{"parsedMovieInfo": arr.Object{"movieTitles": []any{tc["parsed"]}, "year": tc.Int("year")}}
		if (len(Movie(s, m, p, nil)) == 0) != tc.Bool("allowed") {
			t.Fatal(tc)
		}
	}
	why := Movie(s, arr.Object{"id": 1, "title": "Test", "year": 2020}, arr.Object{"movie": arr.Object{"id": 2}, "parsedMovieInfo": arr.Object{"movieTitles": []any{"Test"}, "year": 2010}}, nil)
	if !slices.Contains(why, "year") || !slices.Contains(why, "other movie") {
		t.Fatal(why)
	}
}
func TestEpisodeRules(t *testing.T) {
	s, _ := Settings(nil)
	show := arr.Object{"id": 1, "title": "Some Show", "year": 2026}
	if !namesake("Some Show", "Some Show S01E01", show, []arr.Object{{"id": 2, "title": "Some Show (2020)", "year": 2020}}, s) || namesake("Some Show", "Some Show 2026 S01E01", show, []arr.Object{{"id": 2, "title": "Some Show (2020)", "year": 2020}}, s) {
		t.Fatal("namesake")
	}
	eps := []arr.Object{{"id": 1, "title": "Blue Horizon"}, {"id": 2, "title": "Crimson Forest"}}
	if wrong, _ := episodeMatch("Crimson Forest", show, eps[0], eps); !wrong {
		t.Fatal("wrong episode")
	}
	if !untitled("Some.Show.S01E01.1080p") || untitled("Some.Show.S01E01.Spanish.Fry.1080p") {
		t.Fatal("tail")
	}
	if !subset([]string{"English"}, []string{"English", "German"}) || subset(nil, []string{"English"}) || subset([]string{"German"}, []string{"English"}) {
		t.Fatal("languages")
	}
}
func TestSafety(t *testing.T) {
	for _, tc := range []string{"series", "episode", "profile", "file", "cancel", "normal"} {
		t.Run(tc, func(t *testing.T) {
			s := fakearr.New(t, "Sonarr")
			settings, _ := Settings(nil)
			r := Runner{Sonarr: true, Active: true, Settings: settings, Client: arr.Client{URL: s.URL}, Reserve: func(context.Context) func() { return func() {} }}
			show := arr.Object{"id": 10, "title": "Blue", "monitored": true, "qualityProfileId": 2}
			ep := arr.Object{"id": 5, "seriesId": 10, "monitored": true, "hasFile": false}
			s.Set("GET /series/10", show)
			s.Set("GET /episode/5", ep)
			s.Set("GET /release", []arr.Object{{"approved": true, "guid": "a", "indexerId": 1, "seriesId": 10, "mappedEpisodeInfo": []arr.Object{{"id": 5}}, "quality": arr.Object{}, "languages": []any{}}})
			s.Set("POST /release", arr.Object{"id": 1})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s.Handle("GET /parse", func(w http.ResponseWriter, _ *http.Request) {
				switch tc {
				case "series":
					show["monitored"] = false
				case "episode":
					ep["monitored"] = false
				case "profile":
					show["qualityProfileId"] = 3
				case "file":
					ep["hasFile"] = true
					ep["episodeFileId"] = 8
				case "cancel":
					cancel()
				}
				s.Set("GET /series/10", show)
				s.Set("GET /episode/5", ep)
				w.Write([]byte("{}"))
			})
			if !r.Preflight(ctx) {
				t.Fatal("preflight")
			}
			out, _ := r.Check(ctx, 5, 10)
			if tc == "normal" {
				if s.Count("POST /release") != 1 || out.Outcome != "grabbed" {
					t.Fatal(out)
				}
			} else if s.Count("POST /release") != 0 || tc != "cancel" && out.Outcome != "changed_meanwhile" {
				t.Fatal(tc, out)
			}
		})
	}
}
func TestIndexerHealth(t *testing.T) {
	s := fakearr.New(t, "Radarr")
	r := Runner{Client: arr.Client{URL: s.URL}}
	s.Set("GET /health", []arr.Object{{"source": "IndexerStatusCheck", "message": "Unavailable: A"}})
	s.Set("GET /indexer", []arr.Object{{"name": "A", "enableInteractiveSearch": true}})
	if r.healthy(t.Context(), Snapshot{}) {
		t.Fatal("blocked indexer")
	}
	s.Set("GET /health", []arr.Object{})
	if !r.healthy(t.Context(), Snapshot{}) {
		t.Fatal("healthy")
	}
}

func TestNumberingEvidence(t *testing.T) {
	s := fakearr.New(t, "Sonarr")
	s.Set("GET /parse", arr.Object{})
	eps := []arr.Object{{"id": 1, "title": "Blue Horizon"}, {"id": 2, "title": "Crimson Forest"}}
	s.Set("GET /episode", eps)
	x := Snapshot{Parent: arr.Object{"id": 9, "title": "Some Show"}, Media: eps[0]}
	settings, _ := Settings(nil)
	runner := Runner{Sonarr: true, Settings: settings, Client: arr.Client{URL: s.URL}}
	if !runner.Preflight(t.Context()) {
		t.Fatal("preflight")
	}
	rows := []arr.Object{}
	for j, lang := range []string{"English", "English", "German"} {
		name := "Some.Show.S01E01.1080p"
		if j == 1 {
			name = "Some.Show.S01E01.Crimson.Forest.1080p"
		}
		rows = append(rows, arr.Object{"title": name, "seriesId": 9, "mappedEpisodeInfo": []arr.Object{{"id": 1}}, "approved": true, "quality": arr.Object{}, "languages": []any{map[string]any{"name": lang}}})
	}
	var res Result
	pick, bad := runner.choose(t.Context(), x, rows, &res)
	if bad || pick == nil || !res.Candidates[2].Bool("chosen") || res.Candidates[0].String("verdict") != "rejected" || res.Candidates[1].String("verdict") != "rejected" {
		t.Fatal(res)
	}
}
