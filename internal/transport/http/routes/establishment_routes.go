package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterEstablishmentRoutes registers protected member establishment and re-establishment routes.
func RegisterEstablishmentRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewEstablishmentHandler(svcs.Establishment)

	router.Post("/establishments/initiate", h.Initiate)
	router.Post("/establishments/identifiers/submit", h.SubmitPendingIdentifier)
	router.Post("/establishments/identifiers/discard", h.DiscardPendingIdentifier)
	router.Post("/establishments/identifiers/replace/initiate", h.InitiateIdentifierReplacement)
	router.Post("/establishments/identifiers/replace/complete", h.CompleteIdentifierReplacement)
	router.Post("/establishments/validators/challenge", h.IssueValidatorChallenge)
	router.Post("/establishments/validators/execute", h.ExecuteValidator)
	router.Post("/establishments/authenticators/enroll", h.EnrollAuthenticator)
	router.Post("/establishments/terms/accept", h.AcceptTerms)
	router.Post("/establishments/complete", h.Complete)
	router.Post("/establishments/reestablishment-url", h.GetReestablishmentURL)
}
