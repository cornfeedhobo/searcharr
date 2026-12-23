package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"time"
)

func (t Target) payload() arr.Object {
	switch t.Kind {
	case "movie":
		return arr.Object{"name": "MoviesSearch", "movieIds": []int64{t.ID}}
	case "season":
		return arr.Object{"name": "SeasonSearch", "seriesId": t.Series, "seasonNumber": t.Season}
	case "series":
		return arr.Object{"name": "SeriesSearch", "seriesId": t.Series}
	default:
		return arr.Object{"name": "EpisodeSearch", "episodeIds": []int64{t.ID}}
	}
}
func (m *Manager) native(ctx context.Context, a *agent, i store.Instance, t Target, run int64) (store.Result, bool) {
	release := a.rate.reserve(ctx, int(i.Int("rate_cap")), time.Duration(i.Int("rate_window_minutes"))*time.Minute, time.Duration(i.Int("seconds_between_actions"))*time.Second)
	if release == nil {
		return store.Result{}, false
	}
	r := store.Result{Run: run, Instance: i.ID(), Target: t.ID, Kind: t.Kind, Title: store.Redact(t.Title, i.Client.Key), Key: t.Key, Fingerprint: t.Fingerprint, At: m.Now()}
	var o arr.Object
	e := i.Client.Call(ctx, "POST", "/command", t.payload(), &o, 0)
	switch {
	case arr.Unknown(e):
		r.Status = "unknown"
		r.Block = true
	case e != nil:
		r.Status = "failed"
		release()
	case o.Int("id") > 0:
		r.Status = "submitted"
		r.Command = o.Int("id")
		r.Block = true
	default:
		r.Status = "expired"
	}
	return r, true
}
