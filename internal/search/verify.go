package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"strings"
	"time"
)

type cursor struct{ max, command, item int64 }

func (m *Manager) verify(ctx context.Context, a *agent, i store.Instance) error {
	c := &a.cursor
	if c.max == 0 {
		if e := m.DB.QueryRow(ctx, "select coalesce(max(command_id),0) from search_history_items x join search_history h on h.id=x.run_id where h.instance_id=$1 and x.command_status='submitted'", i.ID()).Scan(&c.max); e != nil {
			return e
		}
	}
	rows, e := m.DB.Query(ctx, `select x.id,x.run_id,x.command_id,x.created_at from search_history_items x join search_history h on h.id=x.run_id where h.instance_id=$1 and x.command_status='submitted' and (x.command_id,x.id)>($2,$3) and x.command_id<=$4 order by x.command_id,x.id limit 51`, i.ID(), c.command, c.item, c.max)
	if e != nil {
		return e
	}
	defer rows.Close()
	var batch []store.Pending
	for rows.Next() {
		var p store.Pending
		if e = rows.Scan(&p.ID, &p.Run, &p.Command, &p.Created); e != nil {
			return e
		}
		batch = append(batch, p)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for _, p := range batch[:min(50, len(batch))] {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		o, err := i.Client.Get(ctx, "/command/"+arr.ID(p.Command))
		c.command, c.item = p.Command, p.ID
		status := "submitted"
		now := m.Now()
		if err != nil {
			if arr.Status(err) != 404 {
				continue
			}
			status = "expired"
		} else {
			switch strings.ToLower(o.String("status")) {
			case "completed":
				status = "completed"
			case "failed", "aborted", "cancelled", "orphaned":
				status = "failed"
			default:
				if now.Sub(p.Created) >= 24*time.Hour {
					status = "expired"
				}
			}
		}
		if e = m.DB.Verify(ctx, p, status, now); e != nil {
			return e
		}
	}
	if len(batch) <= 50 {
		*c = cursor{}
	}
	return nil
}
