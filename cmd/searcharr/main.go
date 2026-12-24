package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/internal/web"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var version = "dev"
var commit = "unknown"

func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
func run() error {
	if len(os.Args) > 1 {
		if len(os.Args) == 2 && os.Args[1] == "--version" {
			fmt.Printf("searcharr %s (commit %s)\n", version, commit)
			return nil
		}
		if len(os.Args) == 2 && os.Args[1] == "--healthcheck" {
			return healthcheck("http://127.0.0.1:8000")
		}
		return errors.New("usage: searcharr [--version | --healthcheck]")
	}
	c, e := config()
	if e != nil {
		return e
	}
	var level slog.Level
	if e := level.UnmarshalText([]byte(c.Level)); e != nil {
		return e
	}
	slog.SetLogLoggerLevel(level)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, e := store.Open(context.Background(), c.DSN, c.Secret)
	if e != nil {
		return e
	}
	defer db.Close()
	db.MaxLogs = c.MaxLogs
	if db.Recover(ctx) != nil || db.Prune(ctx, time.Now(), c.Retention) != nil {
		return errors.New("startup recovery failed")
	}
	if _, err := db.Instances(ctx); err != nil {
		return errors.New("stored credentials unavailable")
	}
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-db.Done():
				return
			case at := <-ticker.C:
				if e := db.Prune(ctx, at, c.Retention); e != nil {
					slog.Warn("housekeeping failed")
				}
			}
		}
	}()
	if c.AuthDisabled && c.ProxyToken == "" {
		slog.Warn("Searcharr authentication disabled. Anyone who can reach this service has full access.")
	}
	app := web.New(db, web.Config{AuthDisabled: c.AuthDisabled, User: c.User, Password: c.Password, Secure: c.Secure, Zone: c.Zone, Proxies: c.Proxies, ProxyToken: c.ProxyToken, Retention: c.Retention, Version: version})
	defer app.Close()
	server := http.Server{Addr: ":8000", Handler: app, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	slog.Info("Searcharr initialized", "version", version)
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	lost := false
	select {
	case <-db.Done():
		lost = true
	case <-ctx.Done():
	case err := <-result:
		return err
	}
	app.Close()
	drain, cancel := context.WithTimeout(context.Background(), 11*time.Minute)
	defer cancel()
	if e := server.Shutdown(drain); e != nil {
		return e
	}
	if lost {
		return errors.New("database ownership lost")
	}
	return nil
}
