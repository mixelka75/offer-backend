package http

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(app *fiber.App, auth fiber.Handler) {
	v1 := app.Group("/v1")

	v1.Get("/state", auth, h.GetState)
	v1.Post("/commands/:kind", auth, h.ExecuteCommand)
}
