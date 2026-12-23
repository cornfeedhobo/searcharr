package browser

import (
	"context"
	"github.com/chromedp/chromedp"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func browser(t *testing.T, h http.Handler) (context.Context, string) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	ctx, stop := chromedp.NewContext(t.Context(),
		chromedp.WithAllocatorOptions(chromedp.ExecPath(os.Getenv("CHROME_BIN"))))
	t.Cleanup(stop)
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	t.Cleanup(cancel)
	return ctx, s.URL
}
func TestBrowser(t *testing.T) {
	ctx, url := browser(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<title>Searcharr</title>")) }))
	run(t, ctx, chromedp.Navigate(url))
	title, err := chromedp.Run(ctx, chromedp.Title())
	if err != nil || title != "Searcharr" {
		t.Fatal(title, err)
	}
}
func run(t *testing.T, ctx context.Context, actions ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	for step, a := range actions {
		if _, err := chromedp.Run(ctx, a); err != nil {
			t.Fatal(step, err)
		}
	}
}
