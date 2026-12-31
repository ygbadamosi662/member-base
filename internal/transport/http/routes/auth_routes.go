package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterPublicAuthRoutes registers member-initiated authentication routes.
func RegisterPublicAuthRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewAuthHandler(svcs.Authentication)

	router.Post("/auth/initiate", h.Initiate)
	router.Post("/auth/attempt/get", h.GetAttempt)
	router.Post("/auth/challenge/issue", h.IssueChallenge)
	router.Post("/auth/evidence/submit", h.SubmitEvidence)
	router.Post("/auth/attempt/cancel", h.CancelAttempt)
}
