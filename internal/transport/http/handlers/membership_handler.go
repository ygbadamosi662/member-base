package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/models"
	"member-base/internal/services/membership"
)

// MembershipHandler handles creator-owned membership management and configuration endpoints.
type MembershipHandler struct {
	svc *membership.Service
}

// NewMembershipHandler creates a new MembershipHandler.
func NewMembershipHandler(svc *membership.Service) *MembershipHandler {
	return &MembershipHandler{svc: svc}
}

func (h *MembershipHandler) Create(c *fiber.Ctx) error {
	var req struct {
		Name               string                           `json:"name"`
		Description        string                           `json:"description"`
		Establishment      models.EstablishmentConfig       `json:"establishment"`
		Authentication     *models.AuthenticationConfig     `json:"authentication"`
		CredentialIssuance *models.CredentialIssuanceConfig `json:"credential_issuance"`
		ContactIdentifier  *string                          `json:"contact_identifier_key"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.CreateMembership(c.UserContext(), CreatorID(c), membership.CreateInput{
		Name:               req.Name,
		Description:        req.Description,
		Establishment:      req.Establishment,
		Authentication:     req.Authentication,
		CredentialIssuance: req.CredentialIssuance,
		ContactIdentifier:  req.ContactIdentifier,
	})
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(cfg)
}

func (h *MembershipHandler) Get(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	m, err := h.svc.GetMembership(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MembershipHandler) List(c *fiber.Ctx) error {
	var req struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
				Error:   "bad_request",
				Message: "Invalid JSON request body",
			})
		}
	}
	items, total, err := h.svc.ListMemberships(c.UserContext(), CreatorID(c), req.Limit, req.Offset)
	if err != nil {
		return WriteError(c, err)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": req.Offset,
	})
}

func (h *MembershipHandler) Update(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
		Name         string `json:"name"`
		Description  string `json:"description"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	m, err := h.svc.UpdateMembership(c.UserContext(), CreatorID(c), req.MembershipID, req.Name, req.Description)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MembershipHandler) SoftDelete(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	if err := h.svc.SoftDeleteMembership(c.UserContext(), CreatorID(c), req.MembershipID); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *MembershipHandler) Restore(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	m, err := h.svc.RestoreMembership(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MembershipHandler) GetConfiguration(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.GetMembershipConfiguration(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(cfg)
}

func (h *MembershipHandler) UpdateEstablishmentConfig(c *fiber.Ctx) error {
	var req struct {
		MembershipID  string                     `json:"membership_id"`
		Establishment models.EstablishmentConfig `json:"establishment"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.UpdateEstablishmentConfig(c.UserContext(), CreatorID(c), req.MembershipID, req.Establishment)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(cfg)
}

func (h *MembershipHandler) UpdateAuthenticationConfig(c *fiber.Ctx) error {
	var req struct {
		MembershipID   string                      `json:"membership_id"`
		Authentication models.AuthenticationConfig `json:"authentication"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.UpdateAuthenticationConfig(c.UserContext(), CreatorID(c), req.MembershipID, req.Authentication)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(cfg)
}

func (h *MembershipHandler) UpdateCredentialIssuanceConfig(c *fiber.Ctx) error {
	var req struct {
		MembershipID       string                          `json:"membership_id"`
		CredentialIssuance models.CredentialIssuanceConfig `json:"credential_issuance"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.UpdateCredentialIssuanceConfig(c.UserContext(), CreatorID(c), req.MembershipID, req.CredentialIssuance)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(cfg)
}

func (h *MembershipHandler) RemoveCredentialIssuanceConfig(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	if err := h.svc.RemoveCredentialIssuanceConfig(c.UserContext(), CreatorID(c), req.MembershipID); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *MembershipHandler) UpdateContactIdentifier(c *fiber.Ctx) error {
	var req struct {
		MembershipID  string  `json:"membership_id"`
		IdentifierKey *string `json:"identifier_key"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	cfg, err := h.svc.UpdateContactIdentifier(c.UserContext(), CreatorID(c), req.MembershipID, req.IdentifierKey)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"contact_identifier": cfg})
}

func (h *MembershipHandler) PublishTermsVersion(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
		Version      string `json:"version"`
		Title        string `json:"title"`
		ContentURL   string `json:"content_url"`
		ContentHash  string `json:"content_hash"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	tv, err := h.svc.PublishTermsVersion(c.UserContext(), CreatorID(c), req.MembershipID, req.Version, req.Title, req.ContentURL, req.ContentHash)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(tv)
}

func (h *MembershipHandler) ListTermsVersions(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	versions, err := h.svc.ListTermsVersions(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": versions})
}

func (h *MembershipHandler) ListAuditEvents(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
		Limit        int    `json:"limit"`
		Offset       int    `json:"offset"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON request body",
		})
	}
	events, total, err := h.svc.ListAuditEvents(c.UserContext(), CreatorID(c), req.MembershipID, req.Limit, req.Offset)
	if err != nil {
		return WriteError(c, err)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"items":  events,
		"total":  total,
		"limit":  limit,
		"offset": req.Offset,
	})
}

func (h *MembershipHandler) ListSelectableDependencyAuthenticators(c *fiber.Ctx) error {
	var req struct {
		MembershipID           string `json:"membership_id"`
		DependencyMembershipID string `json:"dependency_membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	items, err := h.svc.ListSelectableDependencyAuthenticators(c.UserContext(), CreatorID(c), req.MembershipID, req.DependencyMembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
