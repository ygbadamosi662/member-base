package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterPublicCredentialRoutes registers Bearer token validation endpoint for consuming apps.
func RegisterPublicCredentialRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewCredentialHandler(svcs.Credential)
	router.Post("/credentials/validate", h.Validate)
}

// RegisterCreatorCredentialManagementRoutes registers creator-authenticated member credential endpoints.
func RegisterCreatorCredentialManagementRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewCredentialHandler(svcs.Credential)
	router.Post("/credentials/get", h.GetMetadata)
	router.Post("/credentials/revoke", h.Revoke)
}
