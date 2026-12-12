package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
	"offer-backend/internal/shared/logging"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetState(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "careerHandler.GetState")
	defer op.End(&err)

	result, err := h.svc.GetState(ctx)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) ExecuteCommand(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "careerHandler.ExecuteCommand")
	defer op.End(&err)

	var cmd domain.Command
	if err := httpx.ValidateBody(c, &cmd); err != nil {
		return err
	}

	result, err := h.svc.ExecuteCommand(ctx, domain.CommandKind(c.Params("kind")), cmd)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
