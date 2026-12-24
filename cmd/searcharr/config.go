package main

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type settings struct {
	User, Password, Secret, Level, DSN string
	Zone                               *time.Location
	MaxLogs, Retention                 int
	AuthDisabled, Secure               bool
	Proxies                            []netip.Prefix
	ProxyToken                         string
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func config() (settings, error) {
	var c settings
	bad := errors.New("invalid configuration")
	c.DSN = os.Getenv("DATABASE_URL")
	if !strings.HasPrefix(c.DSN, "postgres://") && !strings.HasPrefix(c.DSN, "postgresql://") {
		return c, errors.New("require PostgreSQL DATABASE_URL")
	}
	if _, err := pgx.ParseConfig(c.DSN); err != nil {
		return c, errors.New("invalid DATABASE_URL")
	}
	c.Secret = os.Getenv("SECRET_KEY")
	var e error
	if c.AuthDisabled, e = strconv.ParseBool(env("AUTH_DISABLED", "false")); e != nil {
		return c, errors.New("invalid AUTH_DISABLED")
	}
	if !c.AuthDisabled {
		c.User = env("AUTH_USERNAME", "admin")
		c.Password = os.Getenv("AUTH_PASSWORD")
		if c.Password == "" {
			return c, errors.New("AUTH_PASSWORD is required")
		}
		if strings.HasPrefix(c.Password, "$2") {
			valid, _ := regexp.MatchString(`^\$2[aby]\$[0-9]{2}\$[a-zA-Z0-9./]{21}[.Oeu][a-zA-Z0-9./]{30}[.CGKOSWaeimquy26]$`, c.Password)
			if _, err := bcrypt.Cost([]byte(c.Password)); !valid || err != nil {
				return c, errors.New("invalid bcrypt credential")
			}
		}
	}
	c.Level = strings.ToUpper(env("LOG_LEVEL", "INFO"))
	switch c.Level {
	case "DEBUG", "INFO", "WARN", "ERROR":
	default:
		return c, bad
	}
	if c.Zone, e = time.LoadLocation(env("TZ", "Europe/Berlin")); e != nil {
		return c, bad
	}
	if c.MaxLogs, e = strconv.Atoi(env("MAX_LOG_ENTRIES", "10000")); e != nil || c.MaxLogs < 1 {
		return c, bad
	}
	if c.Retention, e = strconv.Atoi(env("HISTORY_RETENTION_DAYS", "365")); e != nil || c.Retention < 0 {
		return c, bad
	}
	if c.Secure, e = strconv.ParseBool(env("COOKIE_SECURE", "false")); e != nil {
		return c, bad
	}
	c.ProxyToken = os.Getenv("FORWARDED_ALLOW_TOKEN")
	for _, ch := range c.ProxyToken {
		if ch < '!' || ch > '~' || ch == ',' {
			return c, errors.New("invalid FORWARDED_ALLOW_TOKEN")
		}
	}
	for _, s := range strings.Split(env("FORWARDED_ALLOW_IPS", "127.0.0.1"), ",") {
		s = strings.TrimSpace(s)
		p, e := netip.ParsePrefix(s)
		if e != nil {
			a, e := netip.ParseAddr(s)
			if e != nil {
				return c, bad
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		c.Proxies = append(c.Proxies, p)
	}
	return c, nil
}
