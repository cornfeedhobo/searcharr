package store

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"time"
)

type Block struct {
	At          time.Time
	Grab, Empty bool
	Fingerprint string
}
type Progress struct {
	Blocks map[string]Block
	Pauses map[string]bool
	Rounds map[string][]string
}

func (d *DB) Progress(ctx context.Context, i Instance, now time.Time, settings string) (Progress, error) {
	p := Progress{map[string]Block{}, map[string]bool{}, map[string][]string{}}
	rows, e := d.Query(ctx, "select cache_key,searched_at,grabbed_at is not null,no_results_at is not null,coalesce(profile_fingerprint,'') from searched_items where instance_id=$1", i.ID())
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var b Block
		if e = rows.Scan(&k, &b.At, &b.Grab, &b.Empty, &b.Fingerprint); e != nil {
			return p, e
		}
		p.Blocks[k] = b
	}
	if e = rows.Err(); e != nil || i.String("checked_search") == "off" {
		return p, e
	}
	rows, e = d.Query(ctx, "select cache_key from checked_search_pauses where instance_id=$1 and paused_until>$2", i.ID(), now)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if e = rows.Scan(&k); e != nil {
			return p, e
		}
		p.Pauses[k] = true
	}
	if e = rows.Err(); e != nil || i.String("checked_search") != "dry_run" {
		return p, e
	}
	rows, e = d.Query(ctx, "select cache_key,coalesce(profile_fingerprint,'') from checked_search_log where instance_id=$1 and dry_run_round=$2 and settings_fingerprint=$3 and outcome in ('would_grab','no_results','no_clean_hit')", i.ID(), i.Int("dry_run_round"), settings)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var k, f string
		if e = rows.Scan(&k, &f); e != nil {
			return p, e
		}
		p.Rounds[k] = append(p.Rounds[k], f)
	}
	return p, rows.Err()
}
func (d *DB) Profiles(ctx context.Context, i Instance, current arr.Object) error {
	_, e := d.Exec(ctx, "update instances set profile_fingerprints=$1,profile_fingerprints_baseline=coalesce(profile_fingerprints_baseline,$1) where id=$2 and updated_at=$3::text::timestamptz", current, i.ID(), i.Revision())
	return e
}
