package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
	"offer-backend/internal/shared/logging"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetCatalog(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "catalogHandler.GetCatalog")
	defer op.End(&err)

	result, err := h.svc.GetCatalog(ctx)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
