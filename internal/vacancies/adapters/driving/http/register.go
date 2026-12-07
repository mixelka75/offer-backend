package http

import "github.com/gofiber/fiber/v3"

// RegisterRoutes — вакансии публичные, как и каталог: это открытые данные источника.
// /regions регистрируется раньше /:id, иначе «regions» примется за идентификатор.
func (h *Handler) RegisterRoutes(app *fiber.App) {
	v1 := app.Group("/v1")

	v1.Get("/vacancies", h.List)
	v1.Get("/vacancies/regions", h.Regions)
	v1.Get("/vacancies/:id", h.Get)
}
