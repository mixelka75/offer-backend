package http

import (
	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/iam/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
)

type Middleware struct {
	svc ports.Service
}

func NewMiddleware(svc ports.Service) *Middleware {
	return &Middleware{svc: svc}
}

func (m *Middleware) Auth() fiber.Handler {
	return func(c fiber.Ctx) error {
		principal, err := m.svc.Authorize(c.Context(), bearerToken(c))
		if err != nil {
			return err
		}

		c.SetContext(shareddomain.WithPrincipal(c.Context(), principal))

		return c.Next()
	}
}
