package browser

import (
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestManualReview(t *testing.T) {
	ctx, url, _ := signed(t)
	s := fakearr.New(t, "Radarr")
	s.Set("GET /queue", arr.Object{"records": []arr.Object{{"id": 1, "downloadId": "A", "trackedDownloadState": "importBlocked", "title": "Unresolved"}}, "totalRecords": 1})
	s.Set("GET /manualimport", []arr.Object{{"path": "one.mkv", "size": 55000000, "movie": arr.Object{"id": 1, "title": "Other"}, "quality": arr.Object{"quality": arr.Object{"id": 1}}}})
	s.Set("GET /parse", arr.Object{"parsedMovieInfo": arr.Object{"movieTitles": []string{"Foreign"}, "year": 2001}})
	s.Set("GET /movie/1", arr.Object{"id": 1, "title": "Other", "year": 2021})
	run(t, ctx, chromedp.Navigate(url+"/instances/new"), chromedp.SendKeys("#name", "Films"), chromedp.SendKeys("#url", s.URL), chromedp.SendKeys("#api_key", "test"), chromedp.Click("#save"), chromedp.WaitVisible(".card"))
	for _, size := range [][2]int64{{390, 844}, {1280, 800}} {
		run(t, ctx, chromedp.EmulateViewport(size[0], size[1]), chromedp.Navigate(url+"/imports"), chromedp.WaitVisible(".foreign"), chromedp.Click(".import"), chromedp.WaitVisible("dialog[open]"), chromedp.Click("#cancel"), chromedp.WaitNotPresent("dialog[open]"))
	}
	if s.Count("POST /command")+s.Count("DELETE /queue/1") != 0 {
		t.Fatal("unconfirmed action")
	}
	s.Set("GET /queue/details", []arr.Object{{"id": 1, "downloadId": "A", "trackedDownloadState": "importBlocked", "title": "Unresolved"}})
	s.Drop("POST /command")
	run(t, ctx, chromedp.Click(".import"), chromedp.WaitVisible("dialog[open]"), chromedp.Click("#submit"), chromedp.WaitVisible("#notice:not(:empty)"))
	if s.Count("POST /command") != 1 {
		t.Fatal("expected one confirmed request")
	}
}
func TestProbeLimit(t *testing.T) {
	ctx, url, _ := signed(t)
	s := fakearr.New(t, "Radarr")
	var active, peak atomic.Int32
	gate := make(chan struct{})
	defer close(gate)
	var rows []arr.Object
	for j := int64(1); j <= 5; j++ {
		rows = append(rows, arr.Object{"id": j, "downloadId": arr.ID(j), "title": "Review", "trackedDownloadState": "importBlocked"})
	}
	s.Set("GET /queue", arr.Object{"records": rows, "totalRecords": 5})
	s.Handle("GET /manualimport", func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		if n > peak.Load() {
			peak.Store(n)
		}
		select {
		case <-gate:
		case <-r.Context().Done():
		}
	})
	run(t, ctx, chromedp.Navigate(url+"/instances/new"), chromedp.SendKeys("#name", "Library"), chromedp.SendKeys("#url", s.URL), chromedp.SendKeys("#api_key", "test"), chromedp.Click("#save"), chromedp.WaitVisible(".card"), chromedp.Navigate(url+"/imports"), chromedp.WaitVisible(".import"))
	deadline := time.Now().Add(5 * time.Second)
	for active.Load() != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	run(t, ctx, chromedp.Click("#reload"), chromedp.Navigate(url+"/help"), chromedp.WaitVisible("h1"))
	if peak.Load() != 2 || s.Count("GET /manualimport") != 2 {
		t.Fatal(peak.Load(), s.Count("GET /manualimport"))
	}
}

func TestPollDeadline(t *testing.T) {
	ctx, url, d := signed(t)
	s := fakearr.New(t, "Radarr")
	rows := []arr.Object{{"id": 1, "downloadId": "A", "trackedDownloadState": "importBlocked", "title": "Winter Tide", "movieId": 1}}
	s.Set("GET /queue", arr.Object{"records": rows, "totalRecords": 1})
	s.Set("GET /queue/details", rows)
	s.Set("GET /manualimport", []arr.Object{{"path": "/one.mkv", "size": 55000000, "movie": arr.Object{"id": 1, "title": "Winter Tide"}, "quality": arr.Object{"quality": arr.Object{"id": 1}}}})
	s.Set("POST /command", arr.Object{"id": 82})
	s.Set("GET /command/82", arr.Object{"status": "started"})
	if _, e := d.Save(ctx, 0, arr.Object{"name": "Film", "type": "radarr", "url": s.URL, "api_key": "synthetic"}, false); e != nil {
		t.Fatal(e)
	}
	run(t, ctx, chromedp.Navigate(url+"/imports"), chromedp.Click(".import:enabled"), chromedp.WaitVisible("dialog[open]"), chromedp.Click("#submit"), chromedp.WaitVisible("#notice:not(:empty)"))
	// Run the real browser timers, pausing virtual time for each HTTP request.
	ms := 130000.0
	_, err := cdp.Call(ctx, chromedp.FromContext(ctx).Target, emulation.SetVirtualTimePolicy, emulation.SetVirtualTimePolicyParams{Policy: emulation.VirtualTimePolicyPauseIfNetworkFetchesPending, Budget: &ms})
	if err != nil {
		t.Fatal(err)
	}
	limit := time.Now().Add(8 * time.Second)
	for time.Now().Before(limit) {
		notice, e := chromedp.Run(ctx, chromedp.Text("#notice"))
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(notice, "Check the owning queue") {
			if polls := s.Count("GET /command/82"); polls < 1 || polls > 40 || s.Count("POST /command") != 1 {
				t.Fatal(polls)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no deadline after", s.Count("GET /command/82"), "polls")
}
