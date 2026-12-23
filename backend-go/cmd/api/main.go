package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/documents"
	"github.com/Automaat/doctorine/backend-go/internal/garmin"
	"github.com/Automaat/doctorine/backend-go/internal/homeassistant"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/reminders"
	"github.com/Automaat/doctorine/backend-go/internal/server"
	"github.com/Automaat/doctorine/backend-go/internal/withings"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "garmin" {
		os.Exit(runGarmin())
	}
	if len(os.Args) >= 2 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	os.Exit(run())
}

func runGarmin() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := garmin.Command(ctx, os.Args[2:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func healthcheck() int {
	addr := envOr("DOCTORINE_ADDR", ":8000")
	host, port, ok := strings.Cut(addr, ":")
	if !ok {
		port = addr
	}
	if host == "" {
		host = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(host, port) + "/health"
	client := &http.Client{Timeout: 3 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: status", resp.StatusCode)
		return 1
	}
	return 0
}

func loadServerConfig() (server.Config, error) {
	ha, err := homeassistant.LoadConfig(os.Getenv)
	if err != nil {
		return server.Config{}, err
	}
	cfg := server.Config{
		Addr:          envOr("DOCTORINE_ADDR", ":8000"),
		CORSOrigins:   envOr("CORS_ORIGINS", "http://localhost:3001"),
		CookieSecure:  envOr("DOCTORINE_COOKIE_SECURE", "false") == "true",
		UploadDir:     envOr("DOCTORINE_UPLOAD_DIR", "./data/uploads"),
		WebhookURL:    os.Getenv("DOCTORINE_WEBHOOK_URL"),
		HomeAssistant: ha,
	}
	cfg.Outdoors, err = journal.LoadOutdoors(os.Getenv("DOCTORINE_OUTDOOR_AREAS"), nil)
	if err != nil {
		return server.Config{}, err
	}
	if cfg.WebhookURL != "" {
		cfg.WebhookOwner, err = strconv.Atoi(os.Getenv("DOCTORINE_WEBHOOK_OWNER_ID"))
		if err != nil || cfg.WebhookOwner <= 0 {
			return server.Config{}, errors.New("webhook requires DOCTORINE_WEBHOOK_OWNER_ID")
		}
	}
	withingsCfg, enabled, err := withings.Load(os.Getenv)
	if err != nil {
		return server.Config{}, err
	}
	if enabled {
		cfg.Withings = &withingsCfg
	}
	bot, enabled, err := reminders.Load(os.Getenv)
	if err != nil {
		return server.Config{}, err
	}
	if enabled {
		cfg.Telegram = &bot
	}
	journalBot, enabled, err := journal.LoadTelegram(os.Getenv)
	if err != nil {
		return server.Config{}, err
	}
	if enabled {
		if os.Getenv("DATABASE_URL") == "" && os.Getenv("PGHOST") == "" {
			return server.Config{}, errors.New("journal Telegram requires a database")
		}
		cfg.JournalTelegram = &journalBot
	}
	return cfg, nil
}

func run() int {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := loadServerConfig()
	if err != nil {
		logger.Error("invalid server configuration", "err", err)
		return 2
	}
	oidcCfg, oidcEnabled, err := auth.LoadOIDCConfig(os.Getenv)
	if err != nil {
		logger.Error("load OIDC config", "err", err)
		return 2
	}
	if oidcEnabled {
		cfg.OIDC = &oidcCfg
		logger.Info("OIDC login enabled", "issuer", oidcCfg.IssuerURL, "client_id", oidcCfg.ClientID)
	}
	adminUsername := envOr("DOCTORINE_ADMIN_USERNAME", "admin")
	adminPassword := os.Getenv("DOCTORINE_ADMIN_PASSWORD")
	if adminPassword == "" {
		logger.Error("DOCTORINE_ADMIN_PASSWORD is required")
		return 2
	}
	seedDemoData := envOr("DOCTORINE_SEED_DEMO_DATA", "false") == "true"
	if err := os.MkdirAll(cfg.UploadDir, 0o700); err != nil {
		logger.Error("create upload dir", "err", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	deps := server.Deps{}
	dsn := os.Getenv("DATABASE_URL")
	if dsn != "" || os.Getenv("PGHOST") != "" {
		pool, code := initDB(ctx, dsn, logger, adminUsername, adminPassword, seedDemoData)
		if code != 0 {
			return code
		}
		defer pool.Close()
		if err := documents.Cleanup(ctx, pool, cfg.UploadDir, 0); err != nil {
			logger.Error("pending upload deletion failed")
			return 2
		}
		deps.Pool = pool
		if err := cfg.ResolveJournalOwner(ctx, pool, logger); err != nil {
			logger.Error("journal Telegram owner lookup failed")
			return 2
		}
		var workers sync.WaitGroup
		defer func() { stop(); workers.Wait() }()
		if err := cfg.Outdoors.Reconcile(ctx, pool); err != nil {
			logger.Error("outdoor area reconciliation failed")
			return 2
		}
		workers.Go(func() { cfg.Outdoors.Run(ctx, pool, logger) })
		if cfg.JournalTelegram != nil {
			workers.Go(func() { cfg.JournalTelegram.Run(ctx, pool) })
		}
		workers.Go(func() { cfg.HomeAssistant.Run(ctx, pool, logger) })
		workers.Go(func() { cfg.HomeAssistant.RunContext(ctx, pool, logger) })
		if cfg.Telegram != nil {
			workers.Go(func() { cfg.Telegram.Run(ctx, pool, logger) })
		}
	} else {
		logger.Warn("no DB config; DB-backed endpoints disabled")
	}

	handler, drainBackground := server.New(cfg, logger, deps)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	logger.Info("backend listening", "addr", cfg.Addr)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen", "err", err)
			return 1
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown", "err", err)
			return 1
		}
		// Drain background work (e.g. in-flight webhooks) within the remaining
		// shutdown budget before exiting.
		drainBackground(shutdownCtx)
	}
	return 0
}

func initDB(
	ctx context.Context,
	dsn string,
	logger *slog.Logger,
	adminUsername string,
	adminPassword string,
	seedDemoData bool,
) (*pgxpool.Pool, int) {
	pool, err := db.New(ctx, dsn)
	if err != nil {
		logger.Error("open db pool", "err", err)
		return nil, 2
	}
	if err := db.Migrate(ctx, pool); err != nil {
		logger.Error("run migrations", "err", err)
		pool.Close()
		return nil, 2
	}
	adminHash, err := auth.HashPassword(adminPassword)
	if err != nil {
		logger.Error("hash admin password", "err", err)
		pool.Close()
		return nil, 2
	}
	if err := auth.NewStore(pool).UpsertAdmin(ctx, adminUsername, adminHash); err != nil {
		logger.Error("seed admin user", "err", err)
		pool.Close()
		return nil, 2
	}
	logger.Info("admin user ready", "username", adminUsername)
	if seedDemoData {
		if err := db.SeedDemoData(ctx, pool); err != nil {
			logger.Error("seed demo data", "err", err)
			pool.Close()
			return nil, 2
		}
		logger.Info("demo data ready")
	}
	return pool, 0
}

func envOr(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
