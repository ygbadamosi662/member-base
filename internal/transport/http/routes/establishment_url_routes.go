package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterPublicEstablishmentURLRoutes registers public self-service establishment URL endpoints.
func RegisterPublicEstablishmentURLRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewEstablishmentURLHandler(svcs.EstablishmentURL)

	router.Post("/public/establish/resolve", h.ResolvePublic)
	router.Post("/public/establish/start", h.StartOrContinue)
	router.Post("/public/establish/progress", h.GetProgress)
	router.Post("/public/establish/identifiers/submit", h.SubmitIdentifier)
	router.Post("/public/establish/validators/challenge", h.IssueValidatorChallenge)
	router.Post("/public/establish/validators/execute", h.ExecuteValidator)
	router.Post("/public/establish/authenticators/enroll", h.EnrollAuthenticator)
	router.Post("/public/establish/terms/accept", h.AcceptTerms)
	router.Post("/public/establish/complete", h.Complete)
	router.Post("/public/reestablish/resolve", h.ResolveReestablishment)
}

// RegisterCreatorEstablishmentURLRoutes registers creator-authenticated establishment URL management endpoints.
func RegisterCreatorEstablishmentURLRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewEstablishmentURLHandler(svcs.EstablishmentURL)

	router.Post("/memberships/establishment-url/get-or-create", h.GetOrCreate)
	router.Post("/memberships/establishment-url/regenerate", h.Regenerate)
	router.Post("/memberships/establishment-url/disable", h.Disable)
	router.Post("/memberships/establishment-url/enable", h.Enable)
	router.Post("/memberships/establishment-url/revoke", h.Revoke)
}
