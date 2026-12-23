package store

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/jackc/pgx/v5"
	"regexp"
	"strings"
	"sync"
)

var sensitive = regexp.MustCompile("(?i)(https?://|postgres(?:ql)?://|(?:api[_-]?key|authorization|password|secret|token)[ :=]+)[^ ]+")

func Redact(s string, secrets ...string) string {
	for _, key := range secrets {
		if key != "" {
			s = strings.ReplaceAll(s, key, "********")
		}
	}
	return sensitive.ReplaceAllString(s, "[redacted]")
}

type activity struct {
	mu      sync.Mutex
	viewers map[chan arr.Object]bool
}

func (d *DB) Subscribe(debug bool) (<-chan arr.Object, func()) {
	ch := make(chan arr.Object, 500)
	d.mu.Lock()
	if d.viewers == nil {
		d.viewers = make(map[chan arr.Object]bool)
	}
	d.viewers[ch] = debug
	d.mu.Unlock()
	return ch, func() { d.mu.Lock(); delete(d.viewers, ch); d.mu.Unlock() }
}
func (d *DB) Log(ctx context.Context, id int64, name, level, skill, message string, secrets ...string) error {
	var event arr.Object
	e := d.Tx(ctx, func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, "insert into activity_log(instance_id,instance_name,level,skill,message) values(nullif($1::bigint,0),$2,$3,nullif($4,''),$5) returning to_jsonb(activity_log)", id, Redact(name, secrets...), level, skill, Redact(message, secrets...)).Scan(&event)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "delete from activity_log where id in(select id from activity_log order by created_at desc,id desc offset $1)", d.MaxLogs)
		return e
	})
	if e != nil {
		return e
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for ch, debug := range d.viewers {
		if level == "debug" && !debug {
			continue
		}
		select {
		case ch <- event:
		default:
		}
	}
	return nil
}
