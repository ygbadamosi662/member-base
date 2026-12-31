package http

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/middleware"
	"member-base/internal/models"
	"member-base/internal/services"
	"member-base/internal/transport/http/routes"
)

func setupRouter(app *fiber.App, svcs *services.Container) {
	healthHandler := func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok", "service": "member-base"})
	}
	app.Get("/health", healthHandler)
	app.Post("/health", healthHandler)

	// Root API v1 group
	apiV1 := app.Group("/api/v1")

	catalogueHandler := func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(models.GetCatalogue())
	}
	apiV1.Get("/catalogue", catalogueHandler)
	apiV1.Post("/catalogue", catalogueHandler)
	routes.RegisterPublicCreatorRoutes(apiV1, svcs)
	routes.RegisterPublicAuthRoutes(apiV1, svcs)
	routes.RegisterPublicCredentialRoutes(apiV1, svcs)
	routes.RegisterPublicDiscoveryRoutes(apiV1, svcs)
	routes.RegisterPublicEstablishmentURLRoutes(apiV1, svcs)

	// Authentication middleware for all subsequent creator-owned /api/v1 routes
	apiV1.Use(middleware.RequireCreatorAuth(svcs.Creator))

	routes.RegisterCreatorRoutes(apiV1, svcs)
	routes.RegisterMembershipRoutes(apiV1, svcs)
	routes.RegisterMemberRoutes(apiV1, svcs)
	routes.RegisterEstablishmentRoutes(apiV1, svcs)
	routes.RegisterCreatorCredentialManagementRoutes(apiV1, svcs)
	routes.RegisterCreatorEstablishmentURLRoutes(apiV1, svcs)
}
