package integration

import (
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"github.com/cornfeedhobo/searcharr/tests/testdb"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStartup(t *testing.T) {
	ctx := t.Context()
	url := testdb.New(t)
	open := func(key string) *store.DB {
		db, err := store.Open(ctx, url, key)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	db := open("")
	a, err := db.Seal("synthetic")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, "insert into instances(name,type,url,api_key) values('test','radarr','http://localhost',$1)", a)
	if err != nil {
		t.Fatal(err)
	}
	if d, e := store.Open(ctx, url, ""); e == nil {
		d.Close()
		t.Fatal("multiple owners")
	}
	db.Exec(ctx, "insert into instances(name,type,url,api_key) values('bad','radarr','http://bad','invalid')")
	db.Close()
	if d, e := store.Open(ctx, url, "secret"); e == nil {
		d.Close()
		t.Fatal("accepted corrupt key")
	}
	db = open("")
	var previous []byte
	if e := db.QueryRow(ctx, "delete from instances where name='bad' returning api_key").Scan(&previous); e != nil {
		t.Fatal(e)
	}
	if e := db.QueryRow(ctx, "select api_key from instances").Scan(&previous); e != nil || string(previous) != string(a) {
		t.Fatal("transition rollback failed")
	}
	db.Close()
	db = open("secret")
	var b []byte
	err = db.QueryRow(ctx, "select api_key from instances").Scan(&b)
	k, e := db.Unseal(b)
	if err != nil || e != nil || k != "synthetic" || string(a) == string(b) {
		t.Fatal("transition failed")
	}
	db.Close()
	for _, key := range []string{"", "wrong"} {
		if d, e := store.Open(ctx, url, key); e == nil {
			d.Close()
			t.Fatal("accepted bad key")
		}
	}
	db = open("secret")
	defer db.Close()
	h := web.New(db, web.Config{User: "test", Password: "example"})
	defer h.Close()
	health := func(want int) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
		if w.Code != want || strings.Contains(w.Body.String(), "secret") || want == 503 && !strings.Contains(w.Body.String(), "storage_unavailable") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	health(200)
	if _, err = db.Exec(ctx, "alter table app_settings rename to hidden"); err != nil {
		t.Fatal(err)
	}
	health(503)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/login", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	db.Exec(ctx, "alter table hidden rename to app_settings")
	health(200)
	if _, err = db.Exec(ctx, "select pg_terminate_backend($1)", db.OwnerPID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-db.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("owner loss ignored")
	}
	health(503)
}
func TestMigrationRollback(t *testing.T) {
	url := testdb.New(t)
	ctx := t.Context()
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	c.Exec(ctx, "create table search_history(id int)")
	if d, err := store.Open(ctx, url, ""); err == nil {
		d.Close()
		t.Fatal("invalid schema accepted")
	}
	var intact bool
	if err = c.QueryRow(ctx, "select to_regclass('instances') is null and to_regclass('search_history') is not null").Scan(&intact); err != nil || !intact {
		t.Fatal("rollback", err)
	}
	if d, e := store.Open(ctx, "postgres://localhost:1/bad", ""); e == nil {
		d.Close()
		t.Fatal("started without storage")
	}
}
