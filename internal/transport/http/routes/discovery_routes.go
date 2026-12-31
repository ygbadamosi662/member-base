package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterPublicDiscoveryRoutes registers unauthenticated membership discovery endpoints.
func RegisterPublicDiscoveryRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewDiscoveryHandler(svcs.Discovery)

	router.Get("/discovery/identifiers", h.SupportedIdentifiers)
	router.Post("/discovery/identifiers", h.SupportedIdentifiers)
	router.Post("/discovery/search", h.Search)
}
