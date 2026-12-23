package browser

import (
	"fmt"
	"github.com/chromedp/chromedp"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"os"
	"path/filepath"
	"testing"
)

func TestViews(t *testing.T) {
	ctx, url, db := signed(t)
	_, err := db.Save(ctx, 0, arr.Object{"type": "radarr", "name": "Cinema", "api_key": "synthetic", "url": "http://localhost:9", "enabled": false}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `insert into search_history(instance_id,instance_name,skill,status,started_at)
 values(1,'Cinema','search_missing','success','2026-12-23 10:00:00Z');
insert into search_history_items(run_id,title,item_type,command_status,command_id)
 values(1,'Blue Horizon','movie','completed',12),(1,'Crimson Forest','movie','completed',13),(1,'Winter Tide','movie','completed',14)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int64{{390, 844}, {1280, 800}} {
		run(t, ctx, chromedp.EmulateViewport(size[0], size[1]))
		for _, p := range []string{"/history?limit=2", "/searched", "/logs", "/help"} {
			run(t, ctx, chromedp.Navigate(url+p), chromedp.WaitVisible("body[data-ready]"), chromedp.WaitVisible("h1"))
			box, e := chromedp.Run(ctx, chromedp.Dimensions("main"))
			if e != nil || box.Width > size[0] {
				t.Fatal("overflow", p, e)
			}
			if p == "/history?limit=2" {
				if dir := os.Getenv("SCREENSHOT_DIR"); dir != "" {
					png, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
					if err != nil {
						t.Fatal(err)
					}
					if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("history-%dx%d.png", size[0], size[1])), png, 0644); err != nil {
						t.Fatal(err)
					}
				}
				run(t, ctx, chromedp.Click("a[href*='offset=2']"), chromedp.WaitVisible("a[href*='offset=0']"), chromedp.WaitVisible("body[data-ready]"))
				if title, err := chromedp.Run(ctx, chromedp.Text("article h2")); err != nil || title != "Winter Tide" {
					t.Fatal(title, err)
				}
				run(t, ctx, chromedp.Click("#filters summary"), chromedp.WaitVisible("#filters input"), chromedp.SendKeys("#filters input", "\u001b"))
			}
		}
	}
}
