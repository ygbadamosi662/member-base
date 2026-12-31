package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterPublicCreatorRoutes registers unauthenticated creator onboarding routes.
func RegisterPublicCreatorRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewCreatorHandler(svcs.Creator)
	router.Post("/creators/create", h.Create)
}

// RegisterCreatorRoutes registers authenticated creator and credential routes.
func RegisterCreatorRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewCreatorHandler(svcs.Creator)

	router.Post("/creators/get", h.Get)
	router.Post("/creators/credentials/list", h.ListCredentials)
	router.Post("/creators/credentials/issue", h.IssueCredential)
	router.Post("/creators/credentials/rotate", h.RotateCredential)
	router.Post("/creators/credentials/revoke", h.RevokeCredential)
}
