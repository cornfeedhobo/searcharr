package store

import (
	"context"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/jackc/pgx/v5"
	"strings"
)

type Filter struct {
	View, Skill, Kind, Query, Level, Mode, Outcome string
	Instance                                       int64
	Limit, Offset                                  int
	Debug, Current, Different                      bool
}

func (f Filter) query() (string, string, []any) {
	from, order := "search_history", "started_at desc,id desc"
	switch f.View {
	case "items":
		from = `(select x.*,h.status,h.skill,h.instance_id,h.instance_name,h.started_at,i.type as app_type from search_history_items x join search_history h on h.id=x.run_id join instances i on i.id=h.instance_id) v`
		order = "started_at desc,run_id desc,id"
	case "searched":
		from = "(select s.*,i.name instance_name from searched_items s join instances i on i.id=s.instance_id) v"
		order = "searched_at desc,id desc"
	case "activity":
		from = "activity_log"
		order = "created_at desc,id desc"
	case "checked-search":
		from = `(select l.*,i.name instance_name,i.type app_type,i.dry_run_round current_id,
(select count(*) from jsonb_array_elements(l.candidates)c where c->>'verdict'='rejected') rejected_count,
coalesce(l.profile_fingerprint is not null and i.profile_fingerprints_baseline is not null and l.profile_fingerprint is distinct from i.profile_fingerprints->>l.profile_id::text,false) profile_changed,
i.checked_search_settings current_settings
from checked_search_log l join instances i on i.id=l.instance_id) v`
		order = "created_at desc,id desc"
	}
	var args []any
	pred := []string{"true"}
	bind := func(clause string, value any) {
		args = append(args, value)
		pred = append(pred, fmt.Sprintf(clause, len(args)))
	}
	if f.Instance != 0 {
		bind("instance_id=$%d", f.Instance)
	}
	if f.Skill != "" && (f.View == "items" || f.View == "history") {
		bind("skill=$%d", f.Skill)
	}
	if f.Kind != "" && (f.View == "items" || f.View == "searched") {
		bind("item_type=$%d", f.Kind)
	}
	if f.Query != "" && (f.View == "items" || f.View == "checked-search") {
		bind("(strpos(lower(title),lower($%[1]d))>0 or strpos(lower(instance_name),lower($%[1]d))>0)", f.Query)
	}
	if f.View == "activity" {
		if f.Level != "" {
			bind("level=$%d", f.Level)
		}
		if !f.Debug {
			pred = append(pred, "level<>'debug'")
		}
	}
	if f.View == "checked-search" {
		if f.Mode != "" {
			bind("mode=$%d", f.Mode)
		}
		if f.Outcome != "" {
			bind("outcome=$%d", f.Outcome)
		}
		if f.Different {
			pred = append(pred, "arr_pick is not null and arr_pick is distinct from pick")
		}
		if f.Current {
			pred = append(pred, "(mode='active' or dry_run_round=current_id)")
		}
	}
	return " from " + from + " where " + strings.Join(pred, " and "), order, args
}
func (d *DB) Read(ctx context.Context, f Filter, each func(arr.Object) error) (int, error) {
	tx, e := d.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(context.Background())
	from, order, args := f.query()
	var n int
	if f.Limit > 0 {
		if e = tx.QueryRow(ctx, "select count(*)"+from, args...).Scan(&n); e != nil {
			return 0, e
		}
	}
	sql := "select to_jsonb(row_data) from (select *" + from + " order by " + order
	if f.Limit > 0 {
		sql += fmt.Sprintf(" limit $%d offset $%d", len(args)+1, len(args)+2)
		args = append(args, f.Limit, f.Offset)
	}
	rows, e := tx.Query(ctx, sql+") row_data", args...)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	for rows.Next() {
		var o arr.Object
		if e = rows.Scan(&o); e != nil {
			return 0, e
		}
		if e = each(o); e != nil {
			return 0, e
		}
	}
	if e = rows.Err(); e != nil {
		return 0, e
	}
	return n, tx.Commit(ctx)
}
func (d *DB) Clear(ctx context.Context, view string, id int64) (arr.Object, error) {
	out := arr.Object{"status": "cleared"}
	e := d.Tx(ctx, func(tx pgx.Tx) error {
		switch view {
		case "activity":
			_, e := tx.Exec(ctx, "delete from activity_log")
			return e
		case "searched":
			if _, e := tx.Exec(ctx, "select id from instances where $1::bigint=0 or id=$1 order by id for update", id); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, "delete from checked_search_pauses where $1::bigint=0 or instance_id=$1", id); e != nil {
				return e
			}
			res, e := tx.Exec(ctx, "delete from searched_items where $1::bigint=0 or instance_id=$1", id)
			out = arr.Object{"deleted": res.RowsAffected()}
			return e
		case "history":
			res, e := tx.Exec(ctx, "delete from search_history where "+safeHistory)
			if e != nil {
				return e
			}
			var kept int
			if e = tx.QueryRow(ctx, "select count(*) from search_history where not ("+safeHistory+")").Scan(&kept); e != nil {
				return e
			}
			out["kept_open"] = kept
			out["deleted"] = res.RowsAffected()
			return nil
		}
		return invalidInput
	})
	return out, e
}
func (d *DB) Counts(ctx context.Context, id int64) (any, error) {
	if id > 0 {
		var n int
		e := d.QueryRow(ctx, "select count(*) from searched_items where instance_id=$1", id).Scan(&n)
		return arr.Object{"total": n}, e
	}
	rows, e := d.Query(ctx, "select i.id,i.name,count(*) from instances i join searched_items s on s.instance_id=i.id group by i.id order by i.id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []arr.Object{}
	for rows.Next() {
		var id int64
		var name string
		var n int
		if e = rows.Scan(&id, &name, &n); e != nil {
			return nil, e
		}
		out = append(out, arr.Object{"instance_id": id, "instance_name": name, "total": n})
	}
	return out, rows.Err()
}
