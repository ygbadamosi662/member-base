package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/models"
	"member-base/internal/services/discovery"
)

// DiscoveryHandler handles public membership discovery endpoints.
type DiscoveryHandler struct {
	svc *discovery.Service
}

// NewDiscoveryHandler creates a new DiscoveryHandler.
func NewDiscoveryHandler(svc *discovery.Service) *DiscoveryHandler {
	return &DiscoveryHandler{svc: svc}
}

func (h *DiscoveryHandler) SupportedIdentifiers(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"identifiers": h.svc.SupportedIdentifierTypes(),
	})
}

func (h *DiscoveryHandler) Search(c *fiber.Ctx) error {
	var req struct {
		Category     models.IdentifierCategory `json:"category"`
		CountryCode  string                    `json:"country_code"`
		DocumentType string                    `json:"document_type"`
		CustomKey    string                    `json:"custom_key"`
		Value        string                    `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.DiscoverMembershipsWithCustom(c.UserContext(), req.Category, req.CountryCode, req.DocumentType, req.CustomKey, req.Value)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}
