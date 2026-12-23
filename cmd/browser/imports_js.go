package main

import (
	"context"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"net/url"
	"strings"
	"syscall/js"
	"time"
)

type review struct {
	base, id, token, title, info, key string
	card, accept, discard             js.Value
	generation                        int
	busy                              bool
}

var reviews = map[string]*review{}
var pending *review
var removing bool
var generation int
var slots = make(chan struct{}, 2)

func add(parent js.Value, tag, value string) js.Value {
	el := doc.Call("createElement", tag)
	text(el, value)
	parent.Call("appendChild", el)
	return el
}
func counts() {
	var v arr.Object
	if request("GET", "/api/imports/count", nil, &v) != nil {
		text(one("#badge"), "?")
		return
	}
	total := v.Int("total")
	label := ""
	if total > 0 {
		label = arr.ID(total)
	}
	if !v.Bool("complete") {
		if total == 0 {
			label = "?"
		}
		text(one("#counts"), "Some queues are starting or unavailable. Counts are incomplete.")
	} else {
		text(one("#counts"), "")
	}
	text(one("#badge"), label)
}
func lines(v any) string {
	var values []string
	if a, ok := v.([]any); ok {
		for _, s := range a {
			values = append(values, fmt.Sprint(s))
		}
	}
	return strings.Join(values, ", ")
}
func (r *review) enable(on bool) {
	r.discard.Set("disabled", !on)
	r.accept.Set("disabled", !on || r.key == "")
}
func (r *review) preview() {
	defer func() { <-slots }()
	var p arr.Object
	err := request("GET", r.base+"/proposal?download_id="+url.QueryEscape(r.id), nil, &p)
	if r.generation != generation || r.busy {
		return
	}
	if err != nil {
		if strings.HasPrefix(err.Error(), "409") {
			r.card.Call("remove")
			return
		}
		add(r.card, "p", "Proposal unavailable. "+err.Error())
		return
	}
	v := p.Obj("verdict")
	state := v.String("state")
	detail := strings.Join([]string{state, v.String("message"), lines(v["reasons"]), lines(v["details"])}, " ")
	add(r.card, "p", detail).Set("className", state)
	if state == "foreign" {
		r.discard.Set("className", "danger")
	}
	if notes := lines(v["notes"]); notes != "" {
		add(r.card, "p", "Notes · "+notes)
	}
	if uncovered := lines(p["uncovered_episodes"]); uncovered != "" {
		detail += "\nUncovered episodes: " + uncovered
		add(r.card, "p", "Uncovered episodes · "+uncovered)
	}
	r.info = p.String("target") + "\n" + detail
	for _, c := range p.Rows("candidates") {
		file := add(r.card, "details", "")
		label := c.String("relative_path")
		if label == "" {
			label = c.String("path")
		}
		if !c.Bool("video") {
			label += " (ignored)"
		}
		add(file, "summary", label)
		add(file, "p", c.String("path")+" · "+c.String("target")+" · "+c.String("quality")+" · "+lines(c["languages"])+" · "+c.String("release_group"))
		if why := lines(c["objections"]); why != "" {
			add(file, "p", why)
		}
	}
	if p.Bool("importable") {
		r.key = p.String("proposal_key")
		r.enable(true)
	} else {
		add(r.card, "p", "Import locked · "+p.String("why_not"))
	}
}
func refresh() {
	generation++
	g := generation
	var all arr.Object
	if err := request("GET", "/api/imports", nil, &all); err != nil {
		if g == generation {
			notice(err.Error())
		}
		return
	}
	if g != generation {
		return
	}
	parent := one("#downloads")
	text(parent, "")
	reviews = map[string]*review{}
	var queued []*review
	for _, i := range all.Rows("instances") {
		section := add(parent, "section", "")
		add(section, "h2", i.String("name"))
		if !i.Bool("enabled") {
			add(section, "p", "Disabled")
			continue
		}
		link := add(section, "a", "Open queue")
		link.Set("href", i.String("queue_link"))
		link.Set("target", "_blank")
		link.Set("rel", "noreferrer")
		if i.String("error") != "" {
			add(section, "p", "Queue unavailable")
			continue
		}
		if i.Bool("starting") {
			add(section, "p", "App starting")
			continue
		}
		if len(i.Rows("downloads")) == 0 {
			add(section, "p", "No blocked downloads.")
		}
		for _, d := range i.Rows("downloads") {
			card := add(section, "article", "")
			r := &review{base: "/api/imports/" + arr.ID(i.Int("id")), id: d.String("download_id"), token: d.String("confirmation_token"), title: d.String("title"), card: card, generation: g}
			id := fmt.Sprint(len(queued))
			reviews[id] = r
			queued = append(queued, r)
			add(card, "h3", r.title)
			add(card, "p", fmt.Sprintf("%.1f MiB · %s · %s", float64(d.Int("size"))/1048576, d.String("client"), local(d.String("added"))))
			add(card, "p", lines(d["messages"]))
			buttons := add(card, "div", "")
			buttons.Set("className", "row")
			r.accept = add(buttons, "button", "Review import")
			r.accept.Set("className", "import")
			r.discard = add(buttons, "button", "Discard")
			r.accept.Get("dataset").Set("import", id)
			r.discard.Get("dataset").Set("discard", id)
			r.enable(true)
		}
	}
	if len(all.Rows("instances")) == 0 {
		text(parent, "No libraries configured.")
	}
	for _, r := range queued {
		if generation != g {
			return
		}
		slots <- struct{}{}
		if generation != g {
			<-slots
			return
		}
		go r.preview()
	}
}
func (r *review) submit(discard, block bool) {
	kind := "import"
	if discard {
		kind = "discard"
	}
	payload := arr.Object{"download_id": r.id, "confirmation_token": r.token}
	if discard {
		payload["blocklist"] = block
	} else {
		payload["proposal_key"] = r.key
	}
	var v arr.Object
	err := request("POST", r.base+"/"+kind, payload, &v)
	if err != nil {
		notice(err.Error() + " Inspect the queue before retrying.")
	} else if discard {
		notice("Download discarded")
	} else {
		notice(v.String("message"))
		if cid := v.Int("command_id"); cid > 0 {
			r.poll(cid)
		}
	}
	counts()
	if generation == r.generation {
		refresh()
	}
}
func (r *review) poll(cid int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	last := "running"
	for {
		select {
		case <-ctx.Done():
			if last == "confirming" {
				last = "unconfirmed"
			}
			notice("Import " + last + ". Check the owning queue.")
			return
		case <-time.After(3 * time.Second):
		}
		var state arr.Object
		err := requestContext(ctx, "GET", r.base+"/commands/"+arr.ID(cid), nil, &state)
		if err != nil {
			if strings.HasPrefix(err.Error(), "404") || strings.HasPrefix(err.Error(), "409") {
				notice("Tracking lost. Check the owning queue.")
				return
			}
			continue
		}
		last = state.String("state")
		notice(state.String("message"))
		if last != "running" && last != "confirming" {
			return
		}
	}
}
func imports() {
	repeat(time.Minute, counts)
	parent := one("#downloads")
	if !parent.Truthy() {
		return
	}
	dialog := one("#decision")
	on(one("#reload"), "click", func(js.Value) { go refresh() })
	on(parent, "click", func(e js.Value) {
		data := e.Get("target").Get("dataset")
		id := data.Get("import")
		removing = !id.Truthy()
		if removing {
			id = data.Get("discard")
		}
		if !id.Truthy() {
			return
		}
		pending = reviews[id.String()]
		if pending == nil || pending.busy {
			return
		}
		one("#block").Set("hidden", !removing)
		one("#blocklist").Set("checked", true)
		if removing {
			text(one("#heading"), "Discard "+pending.title+"?")
			text(one("#warning"), "This removes the download and files from the client. App-grabbed releases may be marked failed, blocklisted and searched again. Manually added downloads are only removed.")
		} else {
			text(one("#heading"), "Import "+pending.title+"?")
			text(one("#warning"), "The app may move or copy files to "+pending.info)
		}
		dialog.Call("showModal")
	})
	on(one("#cancel"), "click", func(js.Value) { pending = nil; dialog.Call("close") })
	on(one("#submit"), "click", func(js.Value) {
		dialog.Call("close")
		r := pending
		pending = nil
		if r == nil || r.busy || r.generation != generation {
			return
		}
		r.busy = true
		r.enable(false)
		go r.submit(removing, one("#blocklist").Get("checked").Bool())
	})
	on(win, "pagehide", func(js.Value) { generation++ })
	go refresh()
}
