package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

type Result struct {
	Run, Instance, Target, Command        int64
	Title, Kind, Key, Fingerprint, Status string
	At                                    time.Time
	Block, Grab, Empty                    bool
	Hold                                  string
	Decision                              *Decision
}

func (d *DB) BeginRun(ctx context.Context, i Instance, skill string, at time.Time) (int64, error) {
	var id int64
	e := d.QueryRow(ctx, "insert into search_history(instance_id,instance_name,skill,started_at) values($1,$2,$3,$4) returning id", i.ID(), i.String("name"), skill, at).Scan(&id)
	return id, e
}
func (d *DB) Wanted(ctx context.Context, id int64, n int) error {
	_, e := d.Exec(ctx, "update search_history set wanted_count=$1 where id=$2", n, id)
	return e
}
func (d *DB) Record(ctx context.Context, r Result) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "select id from instances where id=$1 for update", r.Instance); e != nil {
			return e
		}
		var status string
		if e := tx.QueryRow(ctx, "select status from search_history where id=$1 for update", r.Run).Scan(&status); e != nil {
			return e
		}
		if r.Decision != nil {
			done, e := r.recordDecision(ctx, tx)
			if e != nil || done {
				return e
			}
		}
		if r.Status == "" {
			return nil
		}
		var exists bool
		if e := tx.QueryRow(ctx, "select exists(select from search_history_items where run_id=$1 and arr_id=$2 and item_type=$3 and command_id is not distinct from nullif($4::bigint,0))", r.Run, r.Target, r.Kind, r.Command).Scan(&exists); e != nil || exists {
			return e
		}
		var id int64
		key := ""
		if r.Block {
			key = r.Key
		}
		e := tx.QueryRow(ctx, `insert into search_history_items(run_id,title,arr_id,item_type,command_id,command_status,cache_key,created_at,verified_at)
values($1,$2,$3,$4,nullif($5::bigint,0),$6,$7,$8,case when $6 in ('grabbed','no_hit') then $8::timestamptz end) returning id`, r.Run, r.Title, r.Target, r.Kind, r.Command, r.Status, key, r.At).Scan(&id)
		if e != nil {
			return e
		}
		if r.Block {
			for _, k := range []string{r.Key, r.Hold} {
				if k == "" {
					continue
				}
				_, e = tx.Exec(ctx, `insert into searched_items as s(instance_id,cache_key,title,item_type,searched_at,profile_fingerprint,grabbed_at,no_results_at,history_item_id)
values($1,$2,$3,$4,$5,nullif($6,''),case when $7 then $5::timestamptz end,case when $8 then $5::timestamptz end,$9)
on conflict(instance_id,cache_key) do update set title=excluded.title,item_type=excluded.item_type,searched_at=excluded.searched_at,profile_fingerprint=coalesce(excluded.profile_fingerprint,s.profile_fingerprint),grabbed_at=excluded.grabbed_at,no_results_at=excluded.no_results_at,history_item_id=excluded.history_item_id where s.searched_at<=excluded.searched_at`, r.Instance, k, r.Title, r.Kind, r.At, r.Fingerprint, r.Grab, r.Empty, id)
				if e != nil {
					return e
				}
			}
		}
		if status == "error" {
			return settle(ctx, tx, r.Run, false, false, "")
		}
		return nil
	})
}
func settle(ctx context.Context, tx pgx.Tx, id int64, recovery, failed bool, note string) error {
	var previous string
	if e := tx.QueryRow(ctx, "select status from search_history where id=$1 for update", id).Scan(&previous); e != nil {
		return e
	}
	var total, trig, verified, pending, failures, refused int
	e := tx.QueryRow(ctx, `select count(*),count(*) filter(where command_id is not null or command_status in ('grabbed','no_hit','expired')),count(*) filter(where command_status in ('completed','grabbed','no_hit')),count(*) filter(where command_status='submitted'),count(*) filter(where command_status='failed'),count(*) filter(where command_status='failed' and command_id is null) from search_history_items where run_id=$1`, id).Scan(&total, &trig, &verified, &pending, &failures, &refused)
	if e != nil {
		return e
	}
	status := "unverified"
	switch {
	case previous == "error" || failed || recovery && total == 0 || !recovery && total > 0 && refused == total:
		status = "error"
	case pending > 0:
		status = "pending"
	case verified == total:
		status = "success"
	case verified > 0:
		status = "partial"
	case failures > 0:
		status = "failed"
	}
	_, e = tx.Exec(ctx, `update search_history set status=$1,triggered_count=$2,verified_count=$3,finished_at=coalesce(finished_at,now()),error_message=coalesce(nullif($4,''),error_message) where id=$5`, status, trig, verified, note, id)
	return e
}
func (d *DB) Finish(ctx context.Context, id int64, failed bool, note string) error {
	return d.Tx(ctx, func(tx pgx.Tx) error { return settle(ctx, tx, id, false, failed, note) })
}
func (d *DB) Recover(ctx context.Context) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, "select id from search_history where status='running' for update")
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[int64])
		if e != nil {
			return e
		}
		for _, id := range ids {
			if e = settle(ctx, tx, id, true, false, "interrupted by restart"); e != nil {
				return e
			}
		}
		return nil
	})
}

type Pending struct {
	ID, Run, Command int64
	Created          time.Time
}

func (d *DB) Verify(ctx context.Context, p Pending, status string, now time.Time) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		var run string
		if e := tx.QueryRow(ctx, "select status from search_history where id=$1 for update", p.Run).Scan(&run); e != nil {
			return e
		}
		res, e := tx.Exec(ctx, `update search_history_items set command_status=$1,last_checked_at=$2,verified_at=case when $1 in ('completed','failed') then $2::timestamptz end where id=$3 and command_status='submitted'`, status, now, p.ID)
		if e != nil || res.RowsAffected() == 0 {
			return e
		}
		if status == "failed" {
			_, e = tx.Exec(ctx, `delete from searched_items s using search_history_items i,search_history h where i.id=$1 and i.run_id=h.id and s.instance_id=h.instance_id and s.cache_key=i.cache_key and s.history_item_id=i.id`, p.ID)
			if e != nil {
				return e
			}
		}
		if run == "pending" || run == "error" {
			return settle(ctx, tx, p.Run, false, false, "")
		}
		return nil
	})
}
