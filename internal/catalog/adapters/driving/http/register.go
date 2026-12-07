package http

import "github.com/gofiber/fiber/v3"

// RegisterRoutes — каталог доступен гостям, авторизация не нужна.
func (h *Handler) RegisterRoutes(app *fiber.App) {
	app.Get("/v1/catalog", h.GetCatalog)
}
