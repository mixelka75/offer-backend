package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
	"offer-backend/internal/shared/logging"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Generate(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "coachHandler.Generate")
	defer op.End(&err)

	var req domain.GenerateReq
	if err := httpx.ValidateBody(c, &req); err != nil {
		return err
	}

	req.Kind = domain.Kind(c.Params("kind"))
	req.IdempotencyKey = c.Get("Idempotency-Key")

	if n := len(req.IdempotencyKey); n < domain.MinIdempotencyKeyLen || n > domain.MaxIdempotencyKeyLen {
		return domain.ErrBadIdempotencyKey
	}

	result, err := h.svc.Generate(ctx, req)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) Usage(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "coachHandler.Usage")
	defer op.End(&err)

	result, err := h.svc.Usage(ctx)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
