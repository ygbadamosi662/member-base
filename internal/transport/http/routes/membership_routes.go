package routes

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services"
	"member-base/internal/transport/http/handlers"
)

// RegisterMembershipRoutes registers protected membership management and configuration routes.
func RegisterMembershipRoutes(protected fiber.Router, svcs *services.Container) {
	h := handlers.NewMembershipHandler(svcs.Membership)

	protected.Post("/memberships/create", h.Create)
	protected.Post("/memberships/get", h.Get)
	protected.Post("/memberships/list", h.List)
	protected.Post("/memberships/update", h.Update)
	protected.Post("/memberships/delete", h.SoftDelete)
	protected.Post("/memberships/restore", h.Restore)

	protected.Post("/memberships/configuration/get", h.GetConfiguration)
	protected.Post("/memberships/configuration/establishment/update", h.UpdateEstablishmentConfig)
	protected.Post("/memberships/configuration/authentication/update", h.UpdateAuthenticationConfig)
	protected.Post("/memberships/configuration/credential-issuance/update", h.UpdateCredentialIssuanceConfig)
	protected.Post("/memberships/configuration/credential-issuance/remove", h.RemoveCredentialIssuanceConfig)
	protected.Post("/memberships/configuration/contact-identifier/update", h.UpdateContactIdentifier)

	protected.Post("/memberships/terms/publish", h.PublishTermsVersion)
	protected.Post("/memberships/terms/list", h.ListTermsVersions)
	protected.Post("/memberships/dependencies/selectable-authenticators", h.ListSelectableDependencyAuthenticators)

	protected.Post("/memberships/audit-events/list", h.ListAuditEvents)
}
