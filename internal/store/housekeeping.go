package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

const safeHistory = `status not in ('pending','running') and not exists(select from search_history_items i where i.run_id=search_history.id and i.command_status='submitted')`

func (d *DB) Prune(ctx context.Context, now time.Time, days int) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		for _, sql := range []string{`delete from checked_search_pauses where paused_until<=$1::timestamptz-interval '24 hours'`,
			`delete from searched_items s using instances i where i.id=s.instance_id and
case when s.grabbed_at is not null then s.grabbed_at+coalesce((i.checked_search_settings->>'search_again_after_days')::int,7)*interval '24 hours'<=$1 and (s.cache_key not like 'upg:%' or i.upgrade_source='wanted_list_only' or i.retry_hours>0 and s.searched_at+i.retry_hours*interval '1 hour'<=$1)
else (s.no_results_at is not null and s.no_results_at+coalesce((i.checked_search_settings->>'search_again_after_days')::int,7)*interval '24 hours'<=$1) or i.retry_hours>0 and s.searched_at+i.retry_hours*interval '1 hour'<=$1 end`} {
			if _, e := tx.Exec(ctx, sql, now); e != nil {
				return e
			}
		}
		if days <= 0 {
			return nil
		}
		cutoff := now.AddDate(0, 0, -days)
		if _, e := tx.Exec(ctx, `delete from checked_search_log l using instances i where l.instance_id=i.id and l.created_at<$1 and l.dry_run_round is distinct from i.dry_run_round`, cutoff); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, "delete from search_history where started_at<$1 and "+safeHistory, cutoff)
		return e
	})
}
