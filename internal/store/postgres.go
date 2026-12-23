package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"sync"
	"time"
)

//go:embed migrations/*.sql
var migrations embed.FS

type DB struct {
	activity
	*pgxpool.Pool
	owner    *pgx.Conn
	OwnerPID uint32
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	Keys
	MaxLogs int
}

func (d *DB) Done() <-chan struct{} { return d.ctx.Done() }
func (d *DB) Close() {
	d.cancel()
	d.wg.Wait()
	d.Pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	d.owner.Close(ctx)
}
func (d *DB) Ready(ctx context.Context) bool {
	if d.ctx.Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var v string
	return d.QueryRow(ctx, "select value from app_settings where key='token_version'").Scan(&v) == nil && d.ctx.Err() == nil
}
func Open(ctx context.Context, url, secret string) (*DB, error) {
	start, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	owner, e := pgx.Connect(start, url)
	if e != nil {
		return nil, errors.New("storage unavailable")
	}
	var locked bool
	if e = owner.QueryRow(start, "select pg_try_advisory_lock(736561726368)").Scan(&locked); e != nil || !locked {
		owner.Close(start)
		return nil, errors.New("database ownership unavailable")
	}
	pool, e := pgxpool.New(start, url)
	if e != nil {
		owner.Close(start)
		return nil, errors.New("invalid pool configuration")
	}
	d := &DB{Pool: pool, owner: owner, OwnerPID: owner.PgConn().PID(), MaxLogs: 10000}
	d.ctx, d.cancel = context.WithCancel(ctx)
	e = d.Tx(start, func(tx pgx.Tx) error {
		if e := migrate(start, tx); e != nil {
			return errors.New("schema migration failed")
		}
		return d.initKeys(start, tx, secret)
	})
	if e != nil {
		d.Close()
		return nil, errors.New("schema or secret initialization failed")
	}
	d.wg.Go(func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-d.ctx.Done():
				return
			case <-tick.C:
				ping, stop := context.WithTimeout(d.ctx, 2*time.Second)
				err := owner.Ping(ping)
				stop()
				if err != nil {
					d.cancel()
					return
				}
			}
		}
	})
	return d, nil
}
func (d *DB) Tx(ctx context.Context, f func(pgx.Tx) error) error {
	tx, e := d.Begin(ctx)
	if e != nil {
		return e
	}
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		tx.Rollback(end)
	}()
	if e = f(tx); e != nil {
		return e
	}
	if e = d.ctx.Err(); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func migrate(ctx context.Context, tx pgx.Tx) error {
	_, e := tx.Exec(ctx, "create table if not exists schema_versions(version text primary key, checksum bytea not null)")
	if e != nil {
		return e
	}
	files, e := migrations.ReadDir("migrations")
	if e != nil {
		return e
	}
	rows, e := tx.Query(ctx, "select version,checksum from schema_versions order by version")
	if e != nil {
		return e
	}
	type version struct {
		Name string
		Hash [32]byte
	}
	var existing []version
	for rows.Next() {
		var v version
		var sum []byte
		if e = rows.Scan(&v.Name, &sum); e != nil {
			return e
		}
		copy(v.Hash[:], sum)
		existing = append(existing, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(existing) > len(files) {
		return errors.New("newer schema")
	}
	for i, file := range files {
		sql, e := migrations.ReadFile("migrations/" + file.Name())
		if e != nil {
			return e
		}
		v := version{file.Name(), sha256.Sum256(sql)}
		if i < len(existing) {
			if existing[i] != v {
				return errors.New("incompatible schema")
			}
			continue
		}
		if _, e = tx.Exec(ctx, string(sql)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "insert into schema_versions values($1,$2)", v.Name, v.Hash[:]); e != nil {
			return e
		}
	}
	return nil
}
