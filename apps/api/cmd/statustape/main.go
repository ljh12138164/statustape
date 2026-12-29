package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"statustape/internal/api"
	"statustape/internal/config"
	"statustape/internal/connectors"
	"statustape/internal/db"
	"statustape/internal/httpfetch"
	"statustape/internal/scheduler"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	cmd := "serve"
	var args []string
	if len(os.Args) > 1 {
		cmd = os.Args[1]
		args = os.Args[2:]
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store := openStore(ctx, cfg, logger)
	defer store.Close()

	if err := store.SyncServices(ctx, cfg.Services); err != nil {
		logger.Error("sync services failed", "err", err)
		os.Exit(1)
	}

	fetcher := httpfetch.New(httpfetch.RelayConfig{
		CFRelayURL:    cfg.CFRelayURL,
		CFRelaySecret: cfg.CFRelaySecret,
		ForceIPv4:     cfg.ForceIPv4,
	})
	conns := connectors.NewRegistry(fetcher)
	sched := scheduler.New(cfg, store, conns, logger)

	switch cmd {
	case "collect":
		fs := flag.NewFlagSet("collect", flag.ExitOnError)
		service := fs.String("service", "", "optional single service slug to collect")
		jsonOut := fs.String("json-out", "", "optional path to write live-status snapshot JSON")
		_ = fs.Parse(args)

		rep, err := sched.RunOnce(ctx, *service)
		if err != nil {
			logger.Error("collect failed", "err", err)
			os.Exit(1)
		}
		fmt.Printf("\n=== StatusTape Collection Summary: %d/%d OK (%.1f%%) ===\n",
			rep.OK, rep.Total, float64(rep.OK)/float64(max(1, rep.Total))*100)
		for _, r := range rep.Results {
			if r.Err != "" {
				fmt.Printf("  [FAIL] %-14s %4dms  err=%s\n", r.Slug, r.DurationMS, r.Err)
			} else {
				fmt.Printf("  [OK]   %-14s %-14s comps=%-3d incs=%-3d %4dms\n", r.Slug, r.Status, r.Components, r.Incidents, r.DurationMS)
			}
		}
		if *jsonOut != "" {
			snap, _ := store.GetLiveStatus(ctx)
			b, _ := json.MarshalIndent(snap, "", "  ")
			_ = os.WriteFile(*jsonOut, b, 0o644)
		}

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		noSched := fs.Bool("no-scheduler", false, "disable background scheduler loop")
		seedCollect := fs.Bool("seed-collect", false, "run one synchronous collect pass before serving")
		_ = fs.Parse(args)

		if *seedCollect {
			logger.Info("running initial seed collection pass")
			_, _ = sched.RunOnce(ctx, "")
		}
		if !*noSched {
			go sched.Start(ctx)
		}

		srv := api.New(cfg, store, logger)
		httpSrv := &http.Server{
			Addr:              cfg.AppAddr,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			WriteTimeout:      20 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(shCtx)
		}()
		logger.Info("statustape api listening", "addr", cfg.AppAddr, "public_url", cfg.PublicSiteURL)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "err", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "usage: statustape [serve|collect]\n")
		os.Exit(2)
	}
}

func openStore(ctx context.Context, cfg *config.Config, logger *slog.Logger) db.Store {
	if cfg.DatabaseURL != "" {
		pg, err := db.NewPGStore(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
		if err == nil {
			logger.Info("connected to PostgreSQL store")
			return pg
		}
		logger.Warn("PostgreSQL unavailable; falling back to in-memory store", "err", err)
	} else {
		logger.Info("DATABASE_URL unset; using in-memory store")
	}
	return db.NewMemStore()
}
