package browser

import (
	"github.com/chromedp/chromedp"
	"testing"
)

func TestChecked(t *testing.T) {
	ctx, url, _ := signed(t)
	for _, size := range [][2]int64{{390, 844}, {1280, 800}} {
		run(t, ctx, chromedp.EmulateViewport(size[0], size[1]), chromedp.Navigate(url+"/checked-search"), chromedp.WaitVisible("body[data-ready]"), chromedp.Click("#filters summary"), chromedp.Click("input[name=current_round]"), chromedp.Click("#filters button"), chromedp.WaitVisible("#export[href*=current_round]"))
	}
}
