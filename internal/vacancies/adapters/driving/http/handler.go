package http

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/shared/adapters/driving/httpx"
	"offer-backend/internal/vacancies/core/domain"
	"offer-backend/internal/vacancies/core/ports"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

// List — GET /v1/vacancies?direction=&region=&q=&noExperience=&page=&perPage=
func (h *Handler) List(c fiber.Ctx) error {
	var filter domain.ListFilter
	if err := c.Bind().Query(&filter); err != nil {
		return domain.ErrBadFilter
	}

	if err := httpx.ValidateStruct(filter); err != nil {
		return domain.ErrBadFilter
	}

	result, err := h.svc.List(c.Context(), filter)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) Get(c fiber.Ctx) error {
	result, err := h.svc.Get(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) Regions(c fiber.Ctx) error {
	result, err := h.svc.Regions(c.Context())
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
