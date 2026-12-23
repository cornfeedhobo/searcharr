package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"testing"
)

func database(t *testing.T) *store.DB {
	t.Helper()
	d, err := store.Open(t.Context(), testdb.New(t), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}
func TestSchema(t *testing.T) {
	d := database(t)
	ctx := t.Context()
	var count int
	if e := d.QueryRow(ctx, "select count(*) from information_schema.columns where table_schema=current_schema() and table_name<>'schema_versions'").Scan(&count); e != nil || count != 99 {
		t.Fatal(count, e)
	}
	if _, e := d.Exec(ctx, "insert into instances(name,type,url,api_key) values('X','sonarr','http://x','k');insert into search_history(instance_id,instance_name,skill) values(1,'X','search_missing');insert into search_history_items(run_id,title,item_type,command_status) values(1,'T','episode','failed');insert into searched_items(instance_id,cache_key,title,item_type,history_item_id) values(1,'ep:1','T','episode',1);delete from search_history"); e != nil {
		t.Fatal(e)
	}
	if e := d.QueryRow(ctx, "select count(*) from searched_items where history_item_id is null").Scan(&count); e != nil || count != 1 {
		t.Fatal(e)
	}
	for _, q := range []string{"update instances set interval_minutes=0", "update instances set quiet_start='24:00'", "update searched_items set grabbed_at=now(),no_results_at=now()"} {
		if _, e := d.Exec(ctx, q); e == nil {
			t.Fatal(q)
		}
	}
	d.Exec(ctx, "delete from instances")
	if e := d.QueryRow(ctx, "select count(*) from searched_items").Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	if e := d.QueryRow(ctx, "select count(*) from pg_indexes where schemaname=current_schema() and indexdef like '%DESC%'").Scan(&count); e != nil || count < 4 {
		t.Fatal(count, e)
	}
}
