package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/checked"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"sync"
	"time"
)

type Manager struct {
	DB     *store.DB
	Zone   *time.Location
	Now    func() time.Time
	mu     sync.Mutex
	agents map[int64]*agent
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}
type agent struct {
	names            checked.Names
	instance         store.Instance
	busy             map[string]context.CancelFunc
	deleting         bool
	health           time.Time
	next             map[string]time.Time
	rate             gate
	cursor           cursor
	repair           repair
	quietLogged, err bool
}

func New(d *store.DB, zone *time.Location, now func() time.Time) *Manager {
	m := &Manager{DB: d, Zone: zone, Now: now, agents: map[int64]*agent{}}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	if all, e := d.Instances(m.ctx); e == nil {
		for _, i := range all {
			m.Reload(i)
		}
	}
	m.wg.Go(func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-m.ctx.Done():
				return
			case <-d.Done():
				m.cancel()
				return
			case <-ticker.C:
				m.tick()
			}
		}
	})
	return m
}
func (m *Manager) Close() { m.cancel(); m.wg.Wait() }
func (m *Manager) Reload(i store.Instance) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[i.ID()]
	if a == nil {
		a = &agent{busy: map[string]context.CancelFunc{}}
		m.agents[i.ID()] = a
	}
	a.instance = i
	m.setup(a)
	a.health = m.Now().Add(10 * time.Second)
	if !i.Bool("enabled") {
		a.stop()
	}
}
func (a *agent) stop() {
	for _, cancel := range a.busy {
		cancel()
	}
}
func (m *Manager) Delete(ctx context.Context, id int64) error {
	m.mu.Lock()
	a := m.agents[id]
	if a == nil {
		m.mu.Unlock()
		return &store.Problem{Code: 404, Detail: "missing instance"}
	}
	a.deleting = true
	a.stop()
	wait, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for len(a.busy) > 0 {
		m.mu.Unlock()
		select {
		case <-wait.Done():
			m.mu.Lock()
			a.deleting = false
			m.mu.Unlock()
			return &store.Problem{Code: 409, Detail: "busy"}
		case <-time.After(50 * time.Millisecond):
		}
		m.mu.Lock()
	}
	m.mu.Unlock()
	e := m.DB.Delete(ctx, id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if e == nil {
		delete(m.agents, id)
	} else {
		a.deleting = false
	}
	return e
}
func (m *Manager) tick() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.agents {
		if a.deleting || !a.instance.Bool("enabled") {
			continue
		}
		m.schedule(a)
		if !m.Now().Before(a.health) {
			a.health = m.Now().Add(5 * time.Minute)
			m.start(a, "health_check", false)
		}
	}
}
func (m *Manager) start(a *agent, skill string, force bool) bool {
	if a.deleting || a.busy[skill] != nil || m.ctx.Err() != nil {
		return false
	}
	ctx, cancel := context.WithCancel(m.ctx)
	a.busy[skill] = cancel
	i := a.instance
	if skill == missing || skill == upgrades {
		a.next[skill] = m.Now().Add(cadence(i, skill))
	}
	m.wg.Go(func() {
		defer func() { cancel(); m.mu.Lock(); delete(a.busy, skill); m.mu.Unlock() }()
		// A move keeps a job's selection settings but changes its destination.
		i.Client.Current = func() (string, string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			return a.instance.Client.URL, a.instance.Client.Key
		}
		switch skill {
		case "health_check":
			m.Health(ctx, i)
		case "verify_commands":
			if err := m.verify(ctx, a, i); err != nil {
				m.log(i, skill, "error", "command verification interrupted")
			}
		default:
			m.run(ctx, a, i, skill, force)
		}
	})
	return true
}
func (m *Manager) Health(ctx context.Context, i store.Instance) (arr.Object, error) {
	o, e := i.Client.Get(ctx, "/system/status")
	state := "online"
	version, app := o.String("version"), o.String("appName")
	if e == nil && (version == "" || app == "" || store.Redact(version, i.Client.Key) != version || store.Redact(app, i.Client.Key) != app) {
		e = &arr.Failure{Code: 502}
	}
	if e != nil {
		state = "offline"
		if arr.Status(e) == 401 || arr.Status(e) == 403 {
			state = "error"
		}
	}
	_, err := m.DB.Exec(ctx, "update instances set connection_status=$1,last_seen_at=case when $1='online' then now() else last_seen_at end where id=$2 and url=$3 and updated_at=$4::text::timestamptz", state, i.ID(), i.Client.URL, i.Revision())
	if err != nil {
		return nil, err
	}
	if e != nil {
		return nil, e
	}
	return arr.Object{"status": state, "version": version, "appName": app}, nil
}
