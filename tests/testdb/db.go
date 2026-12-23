// Package testdb provisions private schemas on a dedicated test database.
package testdb

import (
	"context"
	"crypto/rand"
	"github.com/jackc/pgx/v5"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func New(t testing.TB) string {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Scheme != "postgres" && u.Scheme != "postgresql" || !strings.HasSuffix(u.Path, "_test") || u.Query().Has("dbname") {
		t.Fatal("require TEST_DATABASE_URL pointing to a dedicated *_test database")
	}
	if prod := os.Getenv("DATABASE_URL"); prod != "" {
		c, e := pgx.ParseConfig(prod)
		if e != nil || c.Database == strings.TrimPrefix(u.Path, "/") {
			t.Fatal("test database must be distinct")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	c, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal("cannot connect to test database")
	}
	// Serialize test packages because ownership covers the database.
	if _, err = c.Exec(ctx, "select pg_advisory_lock(736561726369)"); err != nil {
		c.Close(ctx)
		t.Fatal(err)
	}
	name := "test_" + strings.ToLower(rand.Text())
	if _, err = c.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		c.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer c.Close(ctx)
		if _, e := c.Exec(ctx, "DROP SCHEMA "+name+" CASCADE"); e != nil {
			t.Error(e)
		}
	})
	q := u.Query()
	q.Set("search_path", name)
	u.RawQuery = q.Encode()
	return u.String()
}
