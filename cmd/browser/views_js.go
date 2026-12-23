package main

import (
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"syscall/js"
)

func views() {
	times := doc.Call("querySelectorAll", "time")
	for j := 0; j < times.Length(); j++ {
		el := times.Index(j)
		text(el, local(el.Get("textContent").String()))
	}
	params := win.Get("URLSearchParams").New(win.Get("location").Get("search"))
	fields := doc.Call("querySelectorAll", "#filters [name]")
	for n := 0; n < fields.Length(); n++ {
		el := fields.Index(n)
		v := params.Call("get", el.Get("name"))
		if v.Truthy() {
			if el.Get("type").String() == "checkbox" {
				el.Set("checked", v.String() == "true")
			} else {
				el.Set("value", v)
			}
		}
	}
	on(doc, "click", func(e js.Value) {
		b := e.Get("target")
		if id := b.Get("dataset").Get("reset"); id.Truthy() && win.Call("confirm", "Reset this preview round?").Bool() {
			go func() {
				if err := request("POST", "/api/instances/"+id.String()+"/checked-search/reset-dry-run", nil, nil); err != nil {
					notice(err.Error())
					return
				}
				win.Get("location").Call("reload")
			}()
			return
		}
		dest := b.Get("dataset").Get("clear")
		if dest.Truthy() && win.Call("confirm", b.Get("textContent").String()+"?").Bool() {
			go func() {
				if err := request("DELETE", dest.String(), nil, nil); err != nil {
					notice(err.Error())
					return
				}
				win.Get("location").Call("reload")
			}()
		}
	})
	button := one("#live")
	if !button.Truthy() {
		return
	}
	var source js.Value
	events := one("#events")
	on(button, "click", func(js.Value) {
		if source.Truthy() {
			source.Call("close")
			source = js.Undefined()
			text(button, "Start live log")
			return
		}
		source = win.Get("EventSource").New("/api/activity/stream?debug=" + button.Get("dataset").Get("debug").String())
		text(button, "Stop live log")
		on(source, "message", func(e js.Value) {
			var o arr.Object
			if json.Unmarshal([]byte(e.Get("data").String()), &o) != nil {
				return
			}
			el := doc.Call("createElement", "article")
			text(el, local(o.String("created_at"))+" · "+o.String("level")+" · "+o.String("instance_name")+" · "+o.String("message"))
			events.Call("prepend", el)
			if events.Get("childElementCount").Int() > 500 {
				events.Get("lastChild").Call("remove")
			}
		})
		on(source, "error", func(js.Value) { notice("Live stream disconnected. Reconnecting…") })
		on(source, "open", func(js.Value) { notice("") })
	})
}
