package checked

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"time"
)

func (r *Runner) grab(ctx context.Context, x Snapshot, pick arr.Object, timeout time.Duration) (string, string) {
	id := x.Media.Int("id")
	if ctx.Err() != nil {
		return "", ""
	}
	q, e := r.Queue(ctx, id)
	if e != nil {
		return "error", "queue unreadable"
	}
	if q[id] {
		return "changed_meanwhile", "download appeared"
	}
	fresh, reason, e := r.load(ctx, id, x.Parent.Int("id"))
	if e != nil {
		return "error", "target recheck failed"
	}
	if reason != "" {
		return "changed_meanwhile", reason
	}
	if fresh.Profile != x.Profile {
		return "changed_meanwhile", "quality profile changed"
	}
	if x.Has != fresh.Has || x.File != fresh.File {
		return "changed_meanwhile", "file changed"
	}
	if pick.String("guid") == "" || pick.Int("indexerId") < 1 {
		return "error", "release identity missing"
	}
	body := arr.Object{"guid": pick["guid"], "indexerId": pick["indexerId"], "shouldOverride": true, "quality": pick["quality"], "languages": pick["languages"]}
	if r.Sonarr {
		body["seriesId"] = x.Parent.Int("id")
		body["episodeIds"] = []int64{id}
	} else {
		body["movieId"] = id
	}
	if ctx.Err() != nil {
		return "", ""
	}
	var reply arr.Object
	e = r.Client.Call(ctx, "POST", "/release", body, &reply, timeout)
	if arr.Unknown(e) {
		return "grab_uncertain", "inspect queue before retrying"
	}
	if e != nil {
		return "grab_failed", "grab refused"
	}
	return "grabbed", ""
}
