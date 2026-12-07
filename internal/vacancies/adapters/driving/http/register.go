package http

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(app *fiber.App) {
	v1 := app.Group("/v1")

	v1.Get("/vacancies", h.List)
	v1.Get("/vacancies/regions", h.Regions)
	v1.Get("/vacancies/:id", h.Get)
}
