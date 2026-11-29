package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetState(c fiber.Ctx) error {
	result, err := h.svc.GetState(c.Context())
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) ExecuteCommand(c fiber.Ctx) error {
	var cmd domain.Command
	if err := httpx.ValidateBody(c, &cmd); err != nil {
		return err
	}

	result, err := h.svc.ExecuteCommand(c.Context(), domain.CommandKind(c.Params("kind")), cmd)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
