package http

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(app *fiber.App, auth fiber.Handler) {
	app.Post("/v1/resumes/import", auth, h.Import)
}
