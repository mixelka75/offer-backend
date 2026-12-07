package http

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(app *fiber.App, auth fiber.Handler) {
	v1 := app.Group("/v1")

	v1.Post("/auth/register", h.SignUp)
	v1.Post("/auth/login", h.SignIn)
	v1.Delete("/session", auth, h.SignOut)
	v1.Delete("/account", auth, h.DeleteAccount)
}
