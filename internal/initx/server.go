// Package initx — composition root: создаёт адаптеры и сервисы, связывает их и запускает HTTP-сервер.
// Это единственное место, которое знает обо всех модулях сразу.
package initx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/jmoiron/sqlx"

	"offer-backend/config"
	"offer-backend/internal/shared/adapters/driving/httpx"
)

type Server struct {
	fiber  *fiber.App
	cfg    *config.Config
	db     *sqlx.DB
	logger *slog.Logger
}

func NewServer(cfg *config.Config, db *sqlx.DB, logger *slog.Logger) *Server {
	trustProxy := len(cfg.Server.TrustedProxies) > 0

	app := fiber.New(fiber.Config{
		BodyLimit:    cfg.Server.BodyLimitBytes,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
		ErrorHandler: httpx.ErrorHandler(logger),
		// X-Real-IP читается только от доверенных прокси (Caddy в deploy/), иначе берётся адрес соединения.
		ProxyHeader:      "X-Real-IP",
		TrustProxy:       trustProxy,
		TrustProxyConfig: fiber.TrustProxyConfig{Proxies: cfg.Server.TrustedProxies},
	})

	return &Server{fiber: app, cfg: cfg, db: db, logger: logger}
}

// Run блокируется до SIGINT/SIGTERM, затем корректно останавливает сервер и фоновые воркеры.
func (s *Server) Run() (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	s.fiber.Use(recover.New())
	s.fiber.Use(func(c fiber.Ctx) error {
		c.Set(fiber.HeaderXContentTypeOptions, "nosniff")

		return c.Next()
	})
	s.fiber.Get("/health", s.health)

	workers, err := s.MapHandlers()
	if err != nil {
		return fmt.Errorf("initx.Run.MapHandlers: %w", err)
	}

	workers.start(ctx, s.logger)

	listenErr := make(chan error, 1)

	go func() {
		s.logger.Info("offer API listening", slog.String("addr", s.cfg.Server.Host))
		listenErr <- s.fiber.Listen(s.cfg.Server.Host, fiber.ListenConfig{DisableStartupMessage: true})
	}()

	select {
	case err = <-listenErr:
		return fmt.Errorf("initx.Run.Listen: %w", err)
	case <-ctx.Done():
	}

	s.logger.Info("graceful shutdown started")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.Server.ShutdownTimeout)
	defer cancel()

	if err = s.fiber.ShutdownWithContext(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("initx.Run.Shutdown: %w", err)
	}

	return nil
}

type healthResponse struct {
	Status       string `json:"status"`
	AIConfigured bool   `json:"aiConfigured"`
	Model        string `json:"model"`
}

func (s *Server) health(c fiber.Ctx) error {
	if err := s.db.PingContext(c.Context()); err != nil {
		return fmt.Errorf("initx.health.Ping: %w", err)
	}

	return httpx.JSON(c, http.StatusOK, healthResponse{
		Status:       "ok",
		AIConfigured: s.cfg.AI.APIKey != "",
		Model:        s.cfg.AI.Model,
	})
}
