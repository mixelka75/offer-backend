package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"offer-backend/config"
	"offer-backend/db/migrations"
	"offer-backend/internal/initx"
	"offer-backend/pkg/postgres"
)

const (
	healthcheckURL     = "http://127.0.0.1:8080/health"
	healthcheckTimeout = 3 * time.Second
	startupTimeout     = 30 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("server stopped with error", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) (err error) {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	db, err := postgres.Open(ctx, postgres.Config{DSN: cfg.Postgres.DSN, MaxConns: cfg.Postgres.MaxConns})
	if err != nil {
		return err
	}

	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("postgres close", slog.Any("error", closeErr))
		}
	}()

	if err = postgres.Migrate(ctx, db, migrations.Files); err != nil {
		return err
	}

	return initx.NewServer(cfg, db, logger).Run()
}

// healthcheck — для HEALTHCHECK в Dockerfile: в образе нет curl.
func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), healthcheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthcheckURL, nil)
	if err != nil {
		return 1
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 1
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 1
	}

	return 0
}
