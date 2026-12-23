package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/checked"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Instance struct {
	arr.Object
	Client arr.Client
}

func (i Instance) ID() int64        { return i.Int("id") }
func (i Instance) Revision() string { return i.String("updated_at") }
func (i Instance) Public() arr.Object {
	m := arr.Object{}
	for k, v := range i.Object {
		m[k] = v
	}
	m["api_key"] = "********"
	m["api_key_set"] = true
	return m
}

const instanceColumns = "(to_jsonb(i)-'api_key'),api_key"

type scanner interface{ Scan(...any) error }

func (d *DB) scanInstance(row scanner) (Instance, error) {
	var i Instance
	var b []byte
	if e := row.Scan(&i.Object, &b); e != nil {
		return i, e
	}
	key, e := d.Unseal(b)
	if e != nil {
		return i, e
	}
	i.Client = arr.Client{URL: i.String("url"), Key: key, Ready: d.Ready}
	settings, _ := checked.Settings(i.Obj("checked_search_settings"))
	i.Object["checked_search_settings"] = settings
	for _, k := range []string{"quiet_start", "quiet_end"} {
		if v := i.String(k); len(v) > 5 {
			i.Object[k] = v[:5]
		}
	}
	return i, nil
}
func (d *DB) Instance(ctx context.Context, id int64) (Instance, error) {
	return d.scanInstance(d.QueryRow(ctx, "select "+instanceColumns+" from instances i where id=$1", id))
}
func (d *DB) Instances(ctx context.Context) ([]Instance, error) {
	rows, e := d.Query(ctx, "select "+instanceColumns+" from instances i order by type,name,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Instance
	for rows.Next() {
		i, e := d.scanInstance(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

var defaults = arr.Object{"name": "", "type": "", "url": "", "enabled": true, "search_missing_enabled": true, "search_upgrades_enabled": false, "interval_minutes": 15, "retry_hours": 0, "rate_window_minutes": 60, "rate_cap": 25, "missing_per_run": 5, "upgrades_per_run": 1, "seconds_between_actions": 2, "hours_after_release": 9, "search_order": "random", "missing_mode": "episode", "upgrade_source": "monitored_items_only", "quiet_start": nil, "quiet_end": nil, "search_again_after_profile_change": true, "checked_search": "off", "checked_search_settings": arr.Object{}}

func Defaults() arr.Object {
	v := arr.Object{}
	for k, x := range defaults {
		v[k] = x
	}
	return v
}

var control = regexp.MustCompile("[[:cntrl:]]")
var invalidInput = errors.New("invalid instance settings")

func normalize(v arr.Object) error {
	name := strings.TrimSpace(v.String("name"))
	dest := strings.TrimRight(strings.TrimSpace(v.String("url")), "/")
	u, e := url.Parse(dest)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" || strings.ContainsAny(dest, "?#") || strings.HasSuffix(u.Host, ":") || name == "" || utf8.RuneCountInString(name) > 100 || control.MatchString(name) {
		return invalidInput
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return invalidInput
		}
	}
	v["name"], v["url"] = name, dest
	for k, x := range defaults {
		switch x.(type) {
		case bool:
			if _, ok := v[k].(bool); !ok {
				return invalidInput
			}
		case int:
			switch n := v[k].(type) {
			case float64:
				if n != float64(int32(n)) {
					return invalidInput
				}
			case int, int64:
			default:
				return invalidInput
			}
		case string:
			if _, ok := v[k].(string); !ok {
				return invalidInput
			}
		}
	}
	for _, k := range []string{"quiet_start", "quiet_end"} {
		if v[k] == nil || v[k] == "" {
			v[k] = nil
			continue
		}
		q, e := time.Parse("15:04", v.String(k))
		if e != nil {
			return invalidInput
		}
		v[k] = q.Format("15:04")
	}
	if v.Obj("checked_search_settings") == nil {
		return invalidInput
	}
	s, ok := checked.Settings(v.Obj("checked_search_settings"))
	if !ok {
		return invalidInput
	}
	v["checked_search_settings"] = s
	return nil
}

type Problem struct {
	Code   int
	Detail string
}

func (p *Problem) Error() string { return p.Detail }
func Code(e error) int {
	var p *Problem
	if errors.As(e, &p) {
		return p.Code
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return 404
	}
	var pe *pgconn.PgError
	if errors.As(e, &pe) {
		if pe.Code == "23505" && pe.ConstraintName == "destination" {
			return 409
		}
		if pe.Code == "23514" || strings.HasPrefix(pe.Code, "22") {
			return 422
		}
	}
	if errors.Is(e, invalidInput) {
		return 422
	}
	return 503
}
func (d *DB) Save(ctx context.Context, id int64, in arr.Object, partial bool) (Instance, error) {
	var saved Instance
	e := d.Tx(ctx, func(tx pgx.Tx) error {
		var old Instance
		var e error
		v := Defaults()
		if id > 0 {
			old, e = d.scanInstance(tx.QueryRow(ctx, "select "+instanceColumns+" from instances i where id=$1 for update", id))
			if e != nil {
				return e
			}
			for k := range defaults {
				if partial || k == "checked_search" || k == "checked_search_settings" || k == "search_again_after_profile_change" {
					v[k] = old.Object[k]
				}
			}
		}
		for k, x := range in {
			if _, ok := defaults[k]; ok {
				if id > 0 && x == nil && (k == "checked_search" || k == "checked_search_settings" || k == "search_again_after_profile_change") {
					continue
				}
				v[k] = x
			}
		}
		if e = normalize(v); e != nil {
			return e
		}
		if id > 0 && v.String("type") != old.String("type") {
			return invalidInput
		}
		if x, ok := in["confirm_same_library"]; ok {
			if _, ok = x.(bool); !ok || id == 0 {
				return invalidInput
			}
		}
		key := strings.TrimSpace(in.String("api_key"))
		if in["api_key"] != nil {
			if _, ok := in["api_key"].(string); !ok {
				return invalidInput
			}
		}
		if key == "********" {
			key = ""
		}
		if id > 0 && old.Client.URL != v.String("url") && (key == "" || !in.Bool("confirm_same_library")) {
			return &Problem{400, "confirm the same library and supply a fresh key"}
		}
		if key == "" {
			key = old.Client.Key
		}
		if key == "" || control.MatchString(key) {
			return invalidInput
		}
		sealed, e := d.Seal(key)
		if e != nil {
			return e
		}
		if v.String("checked_search") == "dry_run" && old.String("checked_search") != "dry_run" {
			v["dry_run_round_started_at"] = time.Now().UTC()
			v["dry_run_round"] = old.Int("dry_run_round") + 1
		}
		cols, refs := []string{"api_key"}, []string{"$1::bytea"}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			cols = append(cols, k)
			refs = append(refs, "r."+k)
		}
		fields, values := strings.Join(cols, ","), strings.Join(refs, ",")
		source := " from jsonb_populate_record(null::instances,$2::jsonb) r"
		query := "insert into instances as i (" + fields + ") select " + values + source
		args := []any{sealed, v}
		if id > 0 {
			query = fmt.Sprintf("update instances i set (%s)=(select %s%s),updated_at=clock_timestamp() where i.id=$3", fields, values, source)
			args = append(args, id)
		}
		saved, e = d.scanInstance(tx.QueryRow(ctx, query+" returning "+instanceColumns, args...))
		return e
	})
	return saved, e
}
func (d *DB) Delete(ctx context.Context, id int64) error {
	res, e := d.Exec(ctx, "delete from instances where id=$1", id)
	if e == nil && res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return e
}
func Marshal(v any) string { b, _ := json.Marshal(v); return string(b) }
