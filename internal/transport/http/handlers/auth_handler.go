package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/services/authentication"
)

// AuthHandler handles member-initiated on-demand authentication endpoints.
type AuthHandler struct {
	svc *authentication.Service
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(svc *authentication.Service) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Initiate(c *fiber.Ctx) error {
	var req struct {
		MembershipID  string `json:"membership_id"`
		IdentifierKey string `json:"identifier_key"`
		CountryCode   string `json:"country_code"`
		Value         string `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.InitiateAuthentication(c.UserContext(), req.MembershipID, req.IdentifierKey, req.CountryCode, req.Value)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) GetAttempt(c *fiber.Ctx) error {
	var req struct {
		AttemptID string `json:"attempt_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.GetAttempt(c.UserContext(), req.AttemptID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) IssueChallenge(c *fiber.Ctx) error {
	var req struct {
		AttemptID string `json:"attempt_id"`
		TaskID    string `json:"task_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	task, err := h.svc.IssueChallenge(c.UserContext(), req.AttemptID, req.TaskID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(task)
}

func (h *AuthHandler) SubmitEvidence(c *fiber.Ctx) error {
	var req struct {
		AttemptID string `json:"attempt_id"`
		TaskID    string `json:"task_id"`
		authentication.EvidenceInput
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.SubmitEvidence(c.UserContext(), req.AttemptID, req.TaskID, req.EvidenceInput)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) CancelAttempt(c *fiber.Ctx) error {
	var req struct {
		AttemptID string `json:"attempt_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	if err := h.svc.CancelAttempt(c.UserContext(), req.AttemptID); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
