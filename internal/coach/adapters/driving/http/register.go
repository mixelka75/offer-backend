package http

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(app *fiber.App, auth fiber.Handler) {
	v1 := app.Group("/v1")

	v1.Post("/ai/:kind", auth, h.Generate)
	v1.Get("/usage", auth, h.Usage)
}
