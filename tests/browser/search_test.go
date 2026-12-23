package browser

import (
	"fmt"
	"github.com/chromedp/chromedp"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"net/http"
	"testing"
	"time"
)

func TestControls(t *testing.T) {
	for _, size := range [][2]int64{{390, 844}, {1280, 800}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			ctx, url, _ := signed(t)
			run(t, ctx, chromedp.EmulateViewport(size[0], size[1]))
			s := fakearr.New(t, "Radarr")
			run(t, ctx, chromedp.Navigate(url+"/instances/new"), chromedp.SendKeys("#name", "Films"), chromedp.SendKeys("#url", s.URL), chromedp.SendKeys("#api_key", "test"), chromedp.Click("#save"), chromedp.WaitVisible(".card"), chromedp.WaitVisible("body[data-ready]"), chromedp.WaitVisible(".next:not(:empty)"), chromedp.Click("button[data-action^=trigger]"), chromedp.WaitVisible("#notice:not(:empty)"))
		})
	}
}
func TestQuietBusy(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(d.Close)
	s := fakearr.New(t, "Sonarr")
	s.Handle("GET /wanted/missing", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	s.Handle("GET /system/status", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	now := time.Now().UTC()
	_, e = d.Save(t.Context(), 0, arr.Object{"name": "Quiet", "type": "sonarr", "url": s.URL, "api_key": "test", "quiet_start": now.Add(-time.Hour).Format("15:04"), "quiet_end": now.Add(time.Hour).Format("15:04")}, false)
	if e != nil {
		t.Fatal(e)
	}
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	t.Cleanup(h.Close)
	ctx, url := browser(t, h)
	run(t, ctx, chromedp.Navigate(url+"/"), chromedp.SendKeys("#password", "test"), chromedp.Click("#login"), chromedp.WaitVisible(".card[data-state=quiet]"), chromedp.Click("button[data-action=test]"), chromedp.Click("button[data-action^=trigger]"), chromedp.WaitVisible(".card[data-connection=offline][data-state=running]"))
}
