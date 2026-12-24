package main

import (
	"golang.org/x/crypto/bcrypt"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	for _, k := range []string{"AUTH_DISABLED", "AUTH_USERNAME", "AUTH_PASSWORD", "SECRET_KEY", "TZ", "COOKIE_SECURE", "FORWARDED_ALLOW_IPS", "FORWARDED_ALLOW_TOKEN", "LOG_LEVEL", "MAX_LOG_ENTRIES", "HISTORY_RETENTION_DAYS"} {
		t.Setenv(k, "")
	}
	t.Setenv("DATABASE_URL", "postgres:///local")
	t.Run("disabled login", func(t *testing.T) {
		t.Setenv("AUTH_DISABLED", "true")
		if c, err := config(); err != nil || !c.AuthDisabled {
			t.Fatal("passwordless startup", err)
		}
		t.Setenv("AUTH_DISABLED", "false")
		if _, err := config(); err == nil {
			t.Fatal("accepted missing password")
		}
	})
	for _, v := range []string{"", "$2a$bad", "$2b$bad", "$2y$bad", "$2a$04$" + strings.Repeat(".", 52) + "!"} {
		t.Setenv("AUTH_PASSWORD", v)
		if _, e := config(); e == nil || v != "" && strings.Contains(e.Error(), v) {
			t.Fatal("bad password validation")
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("synthetic"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"$2a", "$2b", "$2y"} {
		t.Setenv("AUTH_PASSWORD", prefix+string(hash[3:]))
		if _, err := config(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AUTH_PASSWORD", "example")
	c, e := config()
	if e != nil || c.User != "admin" || c.Zone.String() != "Europe/Berlin" || c.Retention != 365 || c.MaxLogs != 10000 || c.Level != "INFO" || c.Secure || len(c.Proxies) != 1 || c.ProxyToken != "" {
		t.Fatal("defaults", e)
	}
	t.Setenv("FORWARDED_ALLOW_TOKEN", "proxy-secret")
	if c, err := config(); err != nil || c.ProxyToken != "proxy-secret" {
		t.Fatal("proxy token", err)
	}
	for k, v := range map[string]string{"AUTH_DISABLED": "maybe", "DATABASE_URL": "file.db", "TZ": "missing/zone", "MAX_LOG_ENTRIES": "-1", "FORWARDED_ALLOW_IPS": "*", "FORWARDED_ALLOW_TOKEN": "invalid,token", "COOKIE_SECURE": "maybe", "LOG_LEVEL": "invalid", "HISTORY_RETENTION_DAYS": "-1"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, e := config(); e == nil {
				t.Fatal("accepted invalid setting")
			}
		})
	}
}
