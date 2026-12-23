package imports

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"strings"
	"time"
)

type command struct{ id, cid int64 }
type tracking struct {
	download, revision string
	sent               time.Time
	logged             bool
}

func (s *Service) Status(ctx context.Context, i store.Instance, cid int64) (arr.Object, error) {
	k := command{i.ID(), cid}
	s.mu.Lock()
	t := s.tracked[k]
	s.mu.Unlock()
	if t == nil || t.revision != i.Revision() {
		return nil, &store.Problem{Code: 404, Detail: "unknown command"}
	}
	cmd, e := i.Client.Get(ctx, "/command/"+arr.ID(cid))
	if e != nil && arr.Status(e) != 404 {
		return nil, e
	}
	status := strings.ToLower(cmd.String("status"))
	state, msg := "unknown", "Inspect the owning queue"
	switch status {
	case "queued", "started":
		state, msg = "running", "Import in progress"
	case "failed", "cancelled", "aborted":
		state, msg = "failed", map[string]string{"failed": "Import failed. Review queue errors.", "cancelled": "Command cancelled. Check remaining files.", "aborted": "Import aborted. Inspect the client."}[status]
	case "completed":
		state, msg = s.evidence(ctx, i, t, instant(cmd.String("queued")))
	default:
		status = "unknown"
	}
	s.mu.Lock()
	if s.tracked[k] != t {
		s.mu.Unlock()
		return nil, conflict
	}
	log := state != "running" && state != "confirming" && !t.logged
	if log {
		t.logged = true
	}
	s.mu.Unlock()
	if log {
		s.db.Log(ctx, i.ID(), i.String("name"), "info", "import", "Import "+state, i.Client.Key)
	}
	return arr.Object{"command_id": cid, "state": state, "status": status, "message": msg}, nil
}
func (s *Service) evidence(ctx context.Context, i store.Instance, t *tracking, queued time.Time) (string, string) {
	unknown := "Import could not be confirmed. Inspect the queue."
	first, e := i.Client.Get(ctx, "/system/status")
	start := instant(first.String("startTime"))
	if e != nil || start.IsZero() || !start.Before(queued) {
		return "unknown", unknown
	}
	rows, e := i.Client.List(ctx, "/queue/details")
	if e != nil {
		return "unknown", unknown
	}
	visible, matching := false, false
	for _, row := range rows {
		if row.String("downloadId") == t.download {
			visible = true
		}
	}
	if !visible {
		history, e := i.Client.Get(ctx, "/history?downloadId="+arr.Query(t.download)+"&eventType=3")
		if e != nil {
			return "unknown", unknown
		}
		for _, ev := range history.Rows("records") {
			at := instant(ev.String("date"))
			if ev.String("downloadId") == t.download && (ev.String("eventType") == "downloadFolderImported" || ev.Int("eventType") == 3) && !at.IsZero() && !at.Before(queued) {
				matching = true
			}
		}
	}
	last, e := i.Client.Get(ctx, "/system/status")
	if e != nil || !start.Equal(instant(last.String("startTime"))) {
		return "unknown", unknown
	}
	if visible {
		if s.now().Sub(t.sent) < 100*time.Second {
			return "confirming", "Waiting for queue removal"
		}
		if i.String("type") == "sonarr" {
			unknown = "Some episodes may still need importing. Inspect the queue."
		}
		return "unconfirmed", unknown
	}
	if matching {
		return "imported", "Import confirmed"
	}
	return "unknown", unknown
}
