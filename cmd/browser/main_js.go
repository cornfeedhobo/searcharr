//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"io"
	"net/http"
	"strings"
	"syscall/js"
	"time"
)

var win = js.Global()
var doc = win.Get("document")

func one(selector string) js.Value { return doc.Call("querySelector", selector) }
func text(el js.Value, v string) {
	if el.Truthy() {
		el.Set("textContent", v)
	}
}
func on(el js.Value, event string, fn func(js.Value)) {
	if el.Truthy() {
		el.Call("addEventListener", event, js.FuncOf(func(this js.Value, args []js.Value) any { fn(args[0]); return nil }))
	}
}
func notice(v string) { text(one("#notice"), v) }
func request(method, path string, body any, out any) error {
	return requestContext(context.Background(), method, path, body, out)
}
func requestContext(ctx context.Context, method, path string, body any, out any) error {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	r, e := http.NewRequestWithContext(ctx, method, win.Get("location").Get("origin").String()+path, &buf)
	if e != nil {
		return e
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	resp, e := http.DefaultClient.Do(r)
	if e != nil {
		return fmt.Errorf("connection lost, inspect the queue before retrying")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 && !strings.HasSuffix(path, "/test") {
		win.Get("location").Set("href", "/login")
		return fmt.Errorf("sign in required")
	}
	if resp.StatusCode >= 300 {
		var v arr.Object
		json.NewDecoder(resp.Body).Decode(&v)
		return fmt.Errorf("%d %s", resp.StatusCode, v.String("detail"))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	io.Copy(io.Discard, resp.Body)
	return nil
}
func repeat(interval time.Duration, f func()) {
	go func() {
		for {
			f()
			time.Sleep(interval)
		}
	}()
}
func cards() {
	list := doc.Call("querySelectorAll", ".card")
	for i := 0; i < list.Length(); i++ {
		card := list.Index(i)
		id := card.Get("dataset").Get("id").String()
		base := "/api/instances/" + id
		on(card, "click", func(e js.Value) {
			b := e.Get("target")
			action := b.Get("dataset").Get("action")
			if !action.Truthy() {
				return
			}
			method, path := "POST", base+"/"+action.String()
			switch action.String() {
			case "delete":
				if !win.Call("confirm", "Delete this library and its search history?").Bool() {
					return
				}
				method, path = "DELETE", base
			case "test":
				method = "GET"
			}
			b.Set("disabled", true)
			go func() {
				defer b.Set("disabled", false)
				if err := request(method, path, nil, nil); err != nil {
					notice(err.Error())
					return
				}
				if method == "GET" {
					notice("Connection successful")
				} else if strings.Contains(path, "trigger") {
					notice("Job started")
				} else {
					win.Get("location").Call("reload")
				}
			}()
		})
		if !card.Call("querySelector", ".status").Truthy() {
			continue
		}
		repeat(5*time.Second, func() {
			var o arr.Object
			if e := request("GET", base+"/status", nil, &o); e != nil {
				notice(e.Error())
				return
			}
			a := o.Obj("agent_state")
			text(card.Call("querySelector", ".status"), o.String("connection_status")+" · "+a.String("status")+" · last contact "+local(o.String("last_seen_at")))
			card.Get("dataset").Set("state", a.String("status"))
			card.Get("dataset").Set("connection", o.String("connection_status"))
			card.Get("dataset").Set("next", a.String("next_run_at"))
			text(card.Call("querySelector", ".totals"), fmt.Sprintf("Wanted %d · Triggered %d · Verified %d", a.Int("last_wanted"), a.Int("last_triggered"), a.Int("last_verified")))
		})
		repeat(time.Second, func() {
			v := ""
			if x, e := time.Parse(time.RFC3339Nano, card.Get("dataset").Get("next").String()); e == nil {
				v = "Next run in " + max(0, time.Until(x).Round(time.Second)).String()
			}
			text(card.Call("querySelector", ".next"), v)
		})
	}
}
func local(ts string) string {
	if ts == "" {
		return "never"
	}
	return win.Get("Date").New(ts).Call("toLocaleString").String()
}
func main() {
	if cb := one("#confirm"); cb.Truthy() {
		u := one("#url")
		on(u, "input", func(js.Value) {
			changed := strings.TrimRight(strings.TrimSpace(u.Get("value").String()), "/") != u.Get("dataset").Get("old").String()
			cb.Set("checked", false)
			cb.Set("required", changed)
			one("#move").Set("hidden", !changed)
			one("#api_key").Set("required", changed)
		})
	}
	on(doc, "keydown", func(e js.Value) {
		if e.Get("key").String() == "Escape" {
			if el := one("details[open]"); el.Truthy() {
				el.Set("open", false)
				el.Call("querySelector", "summary").Call("focus")
			}
		}
	})
	go func() {
		var v arr.Object
		if request("GET", "/api/health", nil, &v) == nil {
			text(one("#version"), v.String("version"))
		}
	}()
	cards()
	views()
	imports()
	doc.Get("body").Get("dataset").Set("ready", "yes")
	select {}
}
