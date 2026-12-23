package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"slices"
	"sync"
	"time"
)

type reservation struct{ at time.Time }
type gate struct {
	mu    sync.Mutex
	slots []*reservation
	last  time.Time
}

func (g *gate) reserve(ctx context.Context, cap int, window, spacing time.Duration) func() {
	for {
		g.mu.Lock()
		now := time.Now()
		g.slots = slices.DeleteFunc(g.slots, func(s *reservation) bool { return now.Sub(s.at) >= window })
		if ctx.Err() != nil || len(g.slots) >= cap {
			g.mu.Unlock()
			return nil
		}
		if wait := spacing - now.Sub(g.last); wait > 0 {
			g.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(wait):
				continue
			}
		}
		r := &reservation{now}
		g.slots = append(g.slots, r)
		g.last = now
		g.mu.Unlock()
		return func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if j := slices.Index(g.slots, r); j >= 0 {
				g.slots = slices.Delete(g.slots, j, j+1)
			}
		}
	}
}
func due(now, last time.Time, cadence time.Duration) time.Time {
	if last.IsZero() {
		return now.Add(cadence)
	}
	next := last.Add(cadence)
	if next.Before(now.Add(30 * time.Second)) {
		return now.Add(30 * time.Second)
	}
	return next
}
func quiet(now time.Time, start, end string) bool {
	if start == "" || end == "" || start == end {
		return false
	}
	s := now.Format("15:04")
	if start > end {
		return s >= start || s < end
	}
	return s >= start && s < end
}

const missing = "search_missing"
const upgrades = "search_upgrades"

func cadence(i store.Instance, skill string) time.Duration {
	d := time.Duration(i.Int("interval_minutes")) * time.Minute
	if skill == upgrades {
		return 4 * d
	}
	return d
}
func (m *Manager) setup(a *agent) {
	i := a.instance
	now := m.Now()
	a.next = map[string]time.Time{"verify_commands": now.Add(30 * time.Second)}
	for _, k := range []string{missing, upgrades} {
		var last *time.Time
		e := m.DB.QueryRow(m.ctx, "select max(started_at) from search_history where instance_id=$1 and skill=$2", i.ID(), k).Scan(&last)
		if e != nil {
			a.err = true
			return
		}
		if last == nil {
			last = &time.Time{}
		}
		a.next[k] = due(now, *last, cadence(i, k))
	}
	a.err = false
}
func (m *Manager) Trigger(id int64, skill string, force bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil {
		return 404
	}
	if !force && (!a.instance.Bool("enabled") || (skill == missing || skill == upgrades) && (!a.instance.Bool(skill+"_enabled") || m.isQuiet(a))) {
		return 409
	}
	if !m.start(a, skill, force) {
		return 409
	}
	return 200
}
func (m *Manager) Busy(id int64, skill string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	return a != nil && a.busy[skill] != nil
}
func (m *Manager) isQuiet(a *agent) bool {
	return quiet(m.Now().In(m.Zone), a.instance.String("quiet_start"), a.instance.String("quiet_end"))
}
func (m *Manager) schedule(a *agent) {
	now := m.Now()
	i := a.instance
	if !now.Before(a.next["verify_commands"]) {
		a.next["verify_commands"] = now.Add(2 * time.Minute)
		m.start(a, "verify_commands", false)
	}
	if a.err {
		m.setup(a)
		return
	}
	silent := m.isQuiet(a)
	if !silent {
		a.quietLogged = false
	}
	for _, k := range []string{missing, upgrades} {
		if !i.Bool(k+"_enabled") || now.Before(a.next[k]) {
			continue
		}
		late := now.Sub(a.next[k]) > time.Minute
		a.next[k] = now.Add(cadence(i, k))
		if silent {
			if !a.quietLogged {
				a.quietLogged = true
				m.log(i, k, "info", "quiet hours")
			}
			continue
		}
		if !late {
			m.start(a, k, false)
		}
	}
}
func (m *Manager) State(i store.Instance) arr.Object {
	out := arr.Object{"status": "off", "connection_status": i.Object["connection_status"], "last_seen_at": i.Object["last_seen_at"]}
	m.mu.Lock()
	a := m.agents[i.ID()]
	if a != nil {
		if i.Bool("enabled") {
			var next time.Time
			for _, k := range []string{missing, upgrades} {
				if i.Bool(k+"_enabled") && (next.IsZero() || a.next[k].Before(next)) {
					next = a.next[k]
				}
			}
			if !next.IsZero() {
				out["next_run_at"] = next
				out["status"] = "scheduled"
				if m.isQuiet(a) {
					out["status"] = "quiet"
				}
			}
			if a.err {
				out["status"] = "error"
				delete(out, "next_run_at")
			}
		}
		if a.busy[missing] != nil || a.busy[upgrades] != nil {
			out["status"] = "running"
		}
	}
	m.mu.Unlock()
	var n, t, v int
	var last *time.Time
	if m.DB.QueryRow(m.ctx, `select wanted_count,triggered_count,verified_count,(select max(finished_at) from search_history where instance_id=$1 and status<>'error' and coalesce(error_message,'') not like 'paused%') from search_history where instance_id=$1 and finished_at is not null order by finished_at desc,id desc limit 1`, i.ID()).Scan(&n, &t, &v, &last) == nil {
		out["last_wanted"] = n
		out["last_triggered"] = t
		out["last_verified"] = v
		out["last_sync"] = last
	}
	return out
}
