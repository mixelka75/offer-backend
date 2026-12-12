package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/shared/adapters/driving/httpx"
	"offer-backend/internal/shared/logging"
	"offer-backend/internal/vacancies/core/domain"
	"offer-backend/internal/vacancies/core/ports"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "vacanciesHandler.List")
	defer op.End(&err)

	var filter domain.ListFilter
	if err := c.Bind().Query(&filter); err != nil {
		return domain.ErrBadFilter
	}

	if err := httpx.ValidateStruct(filter); err != nil {
		return domain.ErrBadFilter
	}

	result, err := h.svc.List(ctx, filter)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) Get(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "vacanciesHandler.Get")
	defer op.End(&err)

	result, err := h.svc.Get(ctx, c.Params("id"))
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) Regions(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "vacanciesHandler.Regions")
	defer op.End(&err)

	result, err := h.svc.Regions(ctx)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
