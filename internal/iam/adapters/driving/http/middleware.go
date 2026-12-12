package http

import (
	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/iam/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

type Middleware struct {
	svc ports.Service
}

func NewMiddleware(svc ports.Service) *Middleware {
	return &Middleware{svc: svc}
}

func (m *Middleware) Auth() fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := m.authorize(c); err != nil {
			return err
		}

		return c.Next()
	}
}

func (m *Middleware) authorize(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "iamMiddleware.authorize")
	defer op.End(&err)

	principal, err := m.svc.Authorize(ctx, bearerToken(c))
	if err != nil {
		return err
	}

	c.SetContext(shareddomain.WithPrincipal(c.Context(), principal))

	return nil
}
