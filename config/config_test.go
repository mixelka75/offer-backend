package config

import (
	"log/slog"
	"testing"
	"time"
)

func TestLoadDefaultsAndEnv(t *testing.T) {
	// В каталоге config/ нет .env, поэтому работают только переменные ниже и envDefault.
	t.Setenv("DATABASE_URL", "postgres://example/db")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("OPENROUTER_API_KEY", "test-key")
	t.Setenv("AI_USER_DAILY_REQUESTS", "7")
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,172.16.0.0/12")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Postgres.DSN != "postgres://example/db" || cfg.AI.APIKey != "test-key" || cfg.AI.UserDailyRequests != 7 {
		t.Fatalf("env values not applied: %+v", cfg)
	}

	if len(cfg.Server.TrustedProxies) != 2 || cfg.Server.TrustedProxies[1] != "172.16.0.0/12" {
		t.Fatalf("trusted proxies: %v", cfg.Server.TrustedProxies)
	}

	if cfg.Server.LogLevel != slog.LevelDebug {
		t.Fatalf("log level: %v", cfg.Server.LogLevel)
	}

	const sessionTTL = 30 * 24 * time.Hour

	if cfg.IAM.SessionTTL != sessionTTL || cfg.Server.Host != "127.0.0.1:8080" || cfg.Postgres.MaxConns != 16 {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	if _, err := Load(); err == nil {
		t.Fatal("want error without DATABASE_URL")
	}
}
