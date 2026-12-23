package browser

import (
	"context"
	"fmt"
	"github.com/chromedp/chromedp"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"sync/atomic"
	"testing"
	"time"
)

func signed(t *testing.T) (context.Context, string, *store.DB) {
	t.Helper()
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(d.Close)
	h := web.New(d, web.Config{User: "admin", Password: "test"})
	t.Cleanup(h.Close)
	ctx, url := browser(t, h)
	run(t, ctx, chromedp.Navigate(url+"/"), chromedp.SendKeys("#password", "test"), chromedp.Click("#login"), chromedp.WaitVisible("#dashboard"))
	return ctx, url, d
}
func TestTwoDevices(t *testing.T) {
	d, e := store.Open(t.Context(), testdb.New(t), "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(d.Close)
	var seconds atomic.Int64
	h := web.New(d, web.Config{User: "admin", Password: "test", Now: func() time.Time { return time.Unix(1700000000+seconds.Load(), 0) }})
	t.Cleanup(h.Close)
	a, u := browser(t, h)
	b, v := browser(t, h)
	sign := func(ctx context.Context, url string) {
		run(t, ctx, chromedp.Navigate(url+"/"), chromedp.SendKeys("#password", "test"), chromedp.Click("#login"), chromedp.WaitVisible("#dashboard"))
	}
	sign(a, u)
	sign(b, v)
	run(t, a, chromedp.Click("#more summary"), chromedp.Click("#more button"), chromedp.WaitVisible("#login"))
	run(t, b, chromedp.Navigate(v+"/"), chromedp.WaitVisible("#login"))
	sign(b, v)
	seconds.Add(8 * 3600)
	run(t, b, chromedp.Navigate(v+"/instances"), chromedp.WaitVisible("#login"))
}
func TestInstances(t *testing.T) {
	for _, size := range [][2]int64{{390, 844}, {1280, 800}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			ctx, url, _ := signed(t)
			run(t, ctx, chromedp.EmulateViewport(size[0], size[1]))
			arr := fakearr.New(t, "Radarr")
			run(t, ctx, chromedp.Navigate(url+"/instances/new"), chromedp.SendKeys("#name", "Cinema"), chromedp.SendKeys("#url", arr.URL), chromedp.SendKeys("#api_key", "secret"), chromedp.Click("#save"), chromedp.WaitVisible(".next:not(:empty)"), chromedp.Click(".edit"), chromedp.WaitVisible("#api_key"))
			key, err := chromedp.Run(ctx, chromedp.Value("#api_key"))
			if err != nil || key != "" {
				t.Fatal("key disclosed")
			}
			run(t, ctx, chromedp.WaitVisible("body[data-ready]"), chromedp.Clear("#url"), chromedp.SendKeys("#url", arr.URL+"/new"), chromedp.WaitVisible("#confirm"), chromedp.Click("#confirm"), chromedp.SendKeys("#url", "2"), chromedp.WaitVisible("#confirm:not(:checked)"))
			run(t, ctx, chromedp.SetValue("#url", arr.URL+"/new2"), chromedp.Click("#confirm"), chromedp.SendKeys("#api_key", "new-key"), chromedp.Click("#save"))
			run(t, ctx, chromedp.WaitVisible(".card"))
			run(t, ctx, chromedp.Navigate(url+"/instances/new"), chromedp.SendKeys("#name", "Duplicate"), chromedp.SendKeys("#url", arr.URL+"/new2/"), chromedp.SendKeys("#api_key", "new-key"), chromedp.Click("#save"), chromedp.WaitVisible("pre"))
			run(t, ctx, chromedp.Navigate(url+"/"), chromedp.Click("#more summary"), chromedp.Click("#more button"), chromedp.WaitVisible("#login"))
			run(t, ctx, chromedp.Navigate(url+"/instances"), chromedp.WaitVisible("#login"))
		})
	}
}
