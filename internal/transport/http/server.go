package http

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/middleware"
	"member-base/internal/services"
)

// Setup initializes the Fiber HTTP application, middlewares, and routes.
func Setup(_ Config, svcs *services.Container) (*fiber.App, error) {
	app := fiber.New(fiber.Config{
		AppName:      "MemberBase HTTP Gateway",
		ServerHeader: "member-base",
	})

	middleware.SetupMiddlewares(app)
	setupRouter(app, svcs)

	return app, nil
}
