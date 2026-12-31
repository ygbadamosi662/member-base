package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterMemberRoutes registers protected member retrieval, querying, and lifecycle routes.
func RegisterMemberRoutes(router fiber.Router, svcs *services.Container) {
	h := handlers.NewMemberHandler(svcs.Member)

	router.Post("/members/get", h.Get)
	router.Post("/members/lookup", h.LookupByIdentifier)
	router.Post("/members/list", h.List)
	router.Post("/members/progress", h.GetProgress)
	router.Post("/members/identifiers/list", h.ListIdentifiers)
	router.Post("/members/suspend", h.Suspend)
	router.Post("/members/restore", h.Restore)
	router.Post("/members/revoke", h.Revoke)
	router.Post("/members/delete", h.SoftDelete)
	router.Post("/members/history", h.ListLifecycleHistory)
}
