package handlers

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"

	"member-base/internal/services/credential"
)

// CredentialHandler handles member access credential validation and management endpoints.
type CredentialHandler struct {
	svc *credential.Service
}

// NewCredentialHandler creates a new CredentialHandler.
func NewCredentialHandler(svc *credential.Service) *CredentialHandler {
	return &CredentialHandler{svc: svc}
}

func (h *CredentialHandler) Validate(c *fiber.Ctx) error {
	token := extractMemberBearerOrBodyToken(c)
	res, err := h.svc.ValidateToken(c.UserContext(), token)
	if err != nil {
		return WriteError(c, err)
	}
	if !res.Valid {
		return c.Status(fiber.StatusUnauthorized).JSON(res)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *CredentialHandler) GetMetadata(c *fiber.Ctx) error {
	var req struct {
		CredentialID string `json:"credential_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	cred, err := h.svc.GetMetadata(c.UserContext(), CreatorID(c), req.CredentialID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(cred)
}

func (h *CredentialHandler) Revoke(c *fiber.Ctx) error {
	var req struct {
		CredentialID string `json:"credential_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	if err := h.svc.RevokeCredential(c.UserContext(), CreatorID(c), req.CredentialID); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func extractMemberBearerOrBodyToken(c *fiber.Ctx) string {
	authHeader := strings.TrimSpace(c.Get("Authorization"))
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			if tok := strings.TrimSpace(parts[1]); tok != "" {
				return tok
			}
		}
	}
	if len(c.Body()) > 0 {
		var payload struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(c.Body(), &payload); err == nil {
			return strings.TrimSpace(payload.AccessToken)
		}
	}
	return ""
}
