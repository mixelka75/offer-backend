package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetCatalog(c fiber.Ctx) error {
	result, err := h.svc.GetCatalog(c.Context())
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
