package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/models"
	"member-base/internal/services/establishment"
)

// EstablishmentHandler handles member establishment, identifier, validator, authenticator,
// terms acceptance, and re-establishment endpoints.
type EstablishmentHandler struct {
	svc *establishment.Service
}

// NewEstablishmentHandler creates a new EstablishmentHandler.
func NewEstablishmentHandler(svc *establishment.Service) *EstablishmentHandler {
	return &EstablishmentHandler{svc: svc}
}

func (h *EstablishmentHandler) Initiate(c *fiber.Ctx) error {
	var req struct {
		MembershipID       string                                 `json:"membership_id"`
		InitialIdentifiers []establishment.InitialIdentifierInput `json:"initial_identifiers"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, prog, err := h.svc.InitiateEstablishment(c.UserContext(), CreatorID(c), req.MembershipID, req.InitialIdentifiers)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"member": m, "progress": prog})
}

func (h *EstablishmentHandler) SubmitPendingIdentifier(c *fiber.Ctx) error {
	var req struct {
		MemberID      string `json:"member_id"`
		IdentifierKey string `json:"identifier_key"`
		CountryCode   string `json:"country_code"`
		Value         string `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	prog, err := h.svc.SubmitPendingIdentifier(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey, req.CountryCode, req.Value, models.ActorTypeCreator)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(prog)
}

func (h *EstablishmentHandler) DiscardPendingIdentifier(c *fiber.Ctx) error {
	var req struct {
		MemberID      string `json:"member_id"`
		IdentifierKey string `json:"identifier_key"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	if err := h.svc.DiscardPendingIdentifier(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey, models.ActorTypeCreator); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *EstablishmentHandler) IssueValidatorChallenge(c *fiber.Ctx) error {
	var req struct {
		MemberID      string               `json:"member_id"`
		IdentifierKey string               `json:"identifier_key"`
		ValidatorType models.ValidatorType `json:"validator_type"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	task, err := h.svc.IssueValidatorChallenge(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey, req.ValidatorType, models.ActorTypeCreator)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(task)
}

func (h *EstablishmentHandler) ExecuteValidator(c *fiber.Ctx) error {
	var req struct {
		MemberID         string               `json:"member_id"`
		IdentifierKey    string               `json:"identifier_key"`
		ValidatorType    models.ValidatorType `json:"validator_type"`
		VerificationCode string               `json:"verification_code"`
		GoogleIDToken    string               `json:"google_id_token"`
		ExpectedNonce    string               `json:"expected_nonce"`
		ExternalOutcome  string               `json:"external_outcome"`
		SimulateTempErr  bool                 `json:"simulate_temporary_failure"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	task, err := h.svc.ExecuteValidator(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey, req.ValidatorType, establishment.ValidatorInput{
		VerificationCode: req.VerificationCode,
		GoogleIDToken:    req.GoogleIDToken,
		ExpectedNonce:    req.ExpectedNonce,
		ExternalOutcome:  req.ExternalOutcome,
		SimulateTempErr:  req.SimulateTempErr,
	}, models.ActorTypeCreator)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(task)
}

func (h *EstablishmentHandler) InitiateIdentifierReplacement(c *fiber.Ctx) error {
	var req struct {
		MemberID      string `json:"member_id"`
		IdentifierKey string `json:"identifier_key"`
		CountryCode   string `json:"country_code"`
		NewValue      string `json:"new_value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	idRec, err := h.svc.InitiateIdentifierReplacement(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey, req.CountryCode, req.NewValue)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(idRec)
}

func (h *EstablishmentHandler) CompleteIdentifierReplacement(c *fiber.Ctx) error {
	var req struct {
		MemberID      string `json:"member_id"`
		IdentifierKey string `json:"identifier_key"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	idRec, err := h.svc.CompleteIdentifierReplacement(c.UserContext(), CreatorID(c), req.MemberID, req.IdentifierKey)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(idRec)
}

func (h *EstablishmentHandler) EnrollAuthenticator(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
		establishment.EnrollAuthenticatorInput
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.EnrollAuthenticator(c.UserContext(), CreatorID(c), req.MemberID, req.EnrollAuthenticatorInput)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentHandler) AcceptTerms(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
		Version  string `json:"version"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	ta, err := h.svc.AcceptTerms(c.UserContext(), CreatorID(c), req.MemberID, req.Version)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(ta)
}

func (h *EstablishmentHandler) Complete(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, prog, err := h.svc.CompleteEstablishment(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"member": m, "progress": prog})
}

func (h *EstablishmentHandler) GetReestablishmentURL(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
		BaseURL  string `json:"base_url"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	url, err := h.svc.GetOrCreateReestablishmentURL(c.UserContext(), CreatorID(c), req.MemberID, req.BaseURL)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"reestablishment_url": url})
}
