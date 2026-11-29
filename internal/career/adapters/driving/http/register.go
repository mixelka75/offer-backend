package http

import "github.com/gofiber/fiber/v3"

// RegisterRoutes. auth вешается на маршрут, а не на Group("/v1", auth): в fiber такая группа
// работает как Use и закрыла бы все /v1/*, включая регистрацию и каталог.
func (h *Handler) RegisterRoutes(app *fiber.App, auth fiber.Handler) {
	v1 := app.Group("/v1")

	v1.Get("/state", auth, h.GetState)
	v1.Post("/commands/:kind", auth, h.ExecuteCommand)
}
