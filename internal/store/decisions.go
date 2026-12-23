package store

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/jackc/pgx/v5"
)

type Decision struct {
	Mode, Skill, Settings, Outcome, Reason string
	Round, Profile                         int64
	Candidates                             []arr.Object
	First, Pick                            arr.Object
}

func (r Result) recordDecision(ctx context.Context, tx pgx.Tx) (bool, error) {
	d := r.Decision
	var exists bool
	if e := tx.QueryRow(ctx, "select exists(select from checked_search_log where run_id=$1 and cache_key=$2)", r.Run, r.Key).Scan(&exists); e != nil || exists {
		return exists, e
	}
	if d.Candidates == nil {
		d.Candidates = []arr.Object{}
	}
	var round any
	if d.Mode == "dry_run" {
		round = d.Round
	}
	_, e := tx.Exec(ctx, `insert into checked_search_log(instance_id,run_id,mode,skill,arr_id,cache_key,title,created_at,outcome,arr_pick,pick,pick_indexer,pick_score,pick_size,pick_quality,candidates,error_message,profile_fingerprint,profile_id,dry_run_round,settings_fingerprint)
values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,nullif($17,''),nullif($18,''),nullif($19::bigint,0),$20,$21)`, r.Instance, r.Run, d.Mode, d.Skill, r.Target, r.Key, r.Title, r.At, d.Outcome, d.First["title"], d.Pick["title"], d.Pick["indexer"], d.Pick["score"], d.Pick["size"], d.Pick["quality"], d.Candidates, d.Reason, r.Fingerprint, d.Profile, round, d.Settings)
	if e != nil {
		return false, e
	}
	if d.Outcome == "error" || d.Outcome == "grab_failed" {
		_, e = tx.Exec(ctx, `insert into checked_search_pauses as p(instance_id,cache_key,failures,paused_until) values($1,$2,1,$3::timestamptz+interval '6 hours')
on conflict(instance_id,cache_key) do update set
failures=case when p.paused_until<=$3-interval '24 hours' then 1 else p.failures+1 end,
paused_until=$3+case when p.paused_until<=$3-interval '24 hours' then interval '6 hours' when p.failures=1 then interval '12 hours' else interval '24 hours' end`, r.Instance, r.Key, r.At)
	} else {
		_, e = tx.Exec(ctx, "delete from checked_search_pauses where instance_id=$1 and cache_key=$2", r.Instance, r.Key)
	}
	return false, e
}
func (d *DB) ResetRound(ctx context.Context, id int64) (Instance, error) {
	return d.scanInstance(d.QueryRow(ctx, "update instances i set dry_run_round=dry_run_round+1,dry_run_round_started_at=now(),updated_at=clock_timestamp() where id=$1 returning "+instanceColumns, id))
}
