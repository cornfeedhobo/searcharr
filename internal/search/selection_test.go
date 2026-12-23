package search

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"testing"
	"time"
)

func TestSelection(t *testing.T) {
	now := time.Now()
	m := arr.Object{"isAvailable": false, "digitalRelease": "2020-01-01"}
	if available(m) {
		t.Fatal("unavailable")
	}
	delete(m, "digitalRelease")
	if !available(m) {
		t.Fatal()
	}
	if !dense([]arr.Object{{"monitored": true, "airDateUtc": "2020-01-01"}, {"monitored": true, "airDateUtc": "2020-01-01", "hasFile": true}, {"monitored": true, "airDateUtc": "2100-01-01", "hasFile": true}}, now, false) {
		t.Fatal("density")
	}
	s := fakearr.New(t, "Sonarr")
	v := store.Defaults()
	v["type"] = "sonarr"
	v["missing_per_run"] = 2
	v["search_order"] = "oldest_first"
	rows := []arr.Object{}
	for n := 1; n <= 3; n++ {
		kind := "anime"
		if n == 3 {
			kind = "standard"
		}
		rows = append(rows, arr.Object{"id": n, "seriesId": n, "seasonNumber": 1, "series": arr.Object{"seriesType": kind, "title": "Series"}})
	}
	s.Set("GET /wanted/missing", arr.Object{"records": rows, "totalRecords": 3})
	sel := selection{inst: store.Instance{Object: v, Client: arr.Client{URL: s.URL}}, now: now, force: true, limit: 2}
	got, e := sel.missing(t.Context())
	if e != nil || len(got) != 2 || got[1].ID != 3 {
		t.Fatal(got, e)
	}
	p := arr.Object{"id": 1, "name": "Before", "cutoffFormatScore": 10}
	f := fingerprint(p, nil)
	p["name"] = "After"
	if f != fingerprint(p, nil) {
		t.Fatal("renamed")
	}
	p["cutoffFormatScore"] = 9
	if f == fingerprint(p, nil) {
		t.Fatal("threshold")
	}
	sel.limit = 1
	sel.fresh = true
	sel.profiles = map[int64]arr.Object{1: {"upgradeAllowed": true, "cutoffFormatScore": 10}}
	s.Set("GET /series", []arr.Object{{"id": 2, "qualityProfileId": 1, "monitored": true, "statistics": arr.Object{"episodeFileCount": 3}}})
	episodes := []arr.Object{}
	for n, score := range []int{10, 9, -1} {
		episodes = append(episodes, arr.Object{"id": n + 1, "seriesId": 2, "seasonNumber": 1, "monitored": true, "hasFile": true, "episodeFile": arr.Object{"customFormatScore": score}})
	}
	s.Set("GET /episode", episodes)
	got, e = sel.upgrades(t.Context())
	if e != nil || len(got) != 1 || got[0].ID != 3 || got[0].Key != "upg:sea:2:1" {
		t.Fatal(got, e)
	}
}
func TestRetryAcrossModes(t *testing.T) {
	v := store.Defaults()
	v["type"] = "sonarr"
	now := time.Now()
	s := selection{inst: store.Instance{Object: v}, now: now, progress: store.Progress{Blocks: map[string]store.Block{"sea:2:1": {At: now.Add(-time.Hour)}}}}
	ep := Target{Series: 2, Season: 1, Kind: "episode", Key: "ep:2", ID: 2, Air: now.Add(-time.Hour)}
	if !s.eligible(&ep, false) {
		t.Fatal("covered future episode")
	}
	ep.Air = now.Add(-48 * time.Hour)
	if s.eligible(&ep, false) {
		t.Fatal("lost season block")
	}
	v["retry_hours"] = 1
	if !s.eligible(&ep, false) {
		t.Fatal("retry deadline")
	}
	v["upgrade_source"] = "both"
	fake := fakearr.New(t, "Sonarr")
	s.inst.Client.URL = fake.URL
	s.limit = 1
	fake.Set("GET /wanted/cutoff", arr.Object{"records": []arr.Object{{"id": 4, "seriesId": 2, "seasonNumber": 1}}, "totalRecords": 1})
	out, e := s.upgrades(t.Context())
	if e != nil || len(out) != 1 || s.warn == "" {
		t.Fatal("fallback")
	}
}

func TestFingerprintInputs(t *testing.T) {
	p := arr.Object{"cutoff": 2, "items": []arr.Object{{"quality": arr.Object{"id": 2}, "allowed": true}}}
	config := arr.Object{"whitelistedHardcodedSubs": "EN,de,EN", "minimumAge": 12}
	limits := arr.Object{"minSize": 5.0, "quality": arr.Object{"id": 2}}
	release := arr.Object{"required": []any{"Y", "X", "X"}}
	raw := arr.Object{"releaseprofile": []arr.Object{release}, "config/indexer": config, "qualitydefinition": []arr.Object{limits}}
	// Canonical fixture for the pinned profile change rules.
	wire := `{"customFormats":[],"indexerConfig":{"allowHardcodedSubs":null,"maximumSize":null,"minimumAge":12,"retention":null,"whitelistedHardcodedSubs":["de","en"]},"profile":{"cutoff":2,"cutoffFormatScore":null,"formatItems":[],"items":[{"allowed":true,"id":null,"items":[],"quality":2}],"language":null,"minFormatScore":null,"minUpgradeFormatScore":null,"upgradeAllowed":null},"qualityDefinitions":[{"maxSize":null,"minSize":5.0,"quality":2}],"releaseProfiles":[{"enabled":null,"ignored":[],"indexerId":null,"required":["X","Y"],"tags":[]}]}`
	hash := sha256.Sum256([]byte(wire))
	want := hex.EncodeToString(hash[:8])
	check := func(same bool) {
		t.Helper()
		if got := fingerprint(p, sharedRules(raw)); (got == want) != same {
			t.Fatalf("got %s, same as %s = %t", got, want, same)
		}
	}
	check(true)
	p["id"] = 19
	config["rssSyncInterval"] = 55
	config["whitelistedHardcodedSubs"] = "de,en"
	limits["maxSize"] = 0
	limits["preferredSize"] = 10
	release["required"] = "X,Y"
	check(true)
	release["required"] = []any{"X ", "Y"}
	check(false)
	release["required"] = "X,Y"
	config["retention"] = 2
	check(false)
}

func TestOldestAndProfileChange(t *testing.T) {
	s := fakearr.New(t, "Sonarr")
	s.Handle("GET /wanted/missing", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			w.Write([]byte(`{"totalRecords":2,"records":[{"id":1,"seriesId":9,"airDateUtc":"2021-01-01"}]}`))
			return
		}
		w.Write([]byte(`{"totalRecords":2,"records":[{"id":2,"seriesId":9,"airDateUtc":"2020-01-01"}]}`))
	})
	settings := store.Defaults()
	settings["type"] = "sonarr"
	settings["search_order"] = "oldest_first"
	sel := selection{inst: store.Instance{Object: settings, Client: arr.Client{URL: s.URL}}, now: time.Now(), limit: 1}
	rows, e := sel.missing(t.Context())
	if e != nil || len(rows) != 1 || rows[0].ID != 2 {
		t.Fatal(rows, e)
	}
	settings["profile_fingerprints"] = arr.Object{"7": "changed", "8": "original"}
	sel.progress.Blocks = map[string]store.Block{"ep:2": {At: sel.now, Fingerprint: "original"}}
	for _, id := range []int64{7, 8, 9} {
		if sel.eligible(&Target{ID: 2, Kind: "episode", Key: "ep:2", Profile: id}, false) != (id == 7) {
			t.Fatal("wrong profile reopened", id)
		}
	}
}
