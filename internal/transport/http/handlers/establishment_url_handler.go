package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/models"
	"member-base/internal/services/establishment"
	"member-base/internal/services/establishment_url"
)

// EstablishmentURLHandler handles creator URL lifecycle and public self-service establishment endpoints.
type EstablishmentURLHandler struct {
	svc *establishment_url.Service
}

// NewEstablishmentURLHandler creates a new EstablishmentURLHandler.
func NewEstablishmentURLHandler(svc *establishment_url.Service) *EstablishmentURLHandler {
	return &EstablishmentURLHandler{svc: svc}
}

// --- Creator-authenticated endpoints ---

func (h *EstablishmentURLHandler) GetOrCreate(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
		BaseURL      string `json:"base_url"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.GetOrCreateURL(c.UserContext(), CreatorID(c), req.MembershipID, req.BaseURL)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) Regenerate(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
		BaseURL      string `json:"base_url"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.RegenerateURL(c.UserContext(), CreatorID(c), req.MembershipID, req.BaseURL)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) Disable(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.DisableURL(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) Enable(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.EnableURL(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) Revoke(c *fiber.Ctx) error {
	var req struct {
		MembershipID string `json:"membership_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.RevokeURL(c.UserContext(), CreatorID(c), req.MembershipID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

// --- Public self-service endpoints ---

func (h *EstablishmentURLHandler) ResolvePublic(c *fiber.Ctx) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	ctx, err := h.svc.ResolvePublicURL(c.UserContext(), req.Token)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(ctx)
}

func (h *EstablishmentURLHandler) StartOrContinue(c *fiber.Ctx) error {
	var req struct {
		Token              string                                 `json:"token"`
		InitialIdentifiers []establishment.InitialIdentifierInput `json:"initial_identifiers"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.StartOrContinueByURL(c.UserContext(), req.Token, req.InitialIdentifiers)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) GetProgress(c *fiber.Ctx) error {
	var req struct {
		Token    string `json:"token"`
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	prog, err := h.svc.GetProgressByURL(c.UserContext(), req.Token, req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(prog)
}

func (h *EstablishmentURLHandler) SubmitIdentifier(c *fiber.Ctx) error {
	var req struct {
		Token         string `json:"token"`
		MemberID      string `json:"member_id"`
		IdentifierKey string `json:"identifier_key"`
		CountryCode   string `json:"country_code"`
		Value         string `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	prog, err := h.svc.SubmitIdentifierByURL(c.UserContext(), req.Token, req.MemberID, req.IdentifierKey, req.CountryCode, req.Value)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(prog)
}

func (h *EstablishmentURLHandler) IssueValidatorChallenge(c *fiber.Ctx) error {
	var req struct {
		Token         string               `json:"token"`
		MemberID      string               `json:"member_id"`
		IdentifierKey string               `json:"identifier_key"`
		ValidatorType models.ValidatorType `json:"validator_type"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	task, err := h.svc.IssueValidatorChallengeByURL(c.UserContext(), req.Token, req.MemberID, req.IdentifierKey, req.ValidatorType)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(task)
}

func (h *EstablishmentURLHandler) ExecuteValidator(c *fiber.Ctx) error {
	var req struct {
		Token            string               `json:"token"`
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
	task, err := h.svc.ExecuteValidatorByURL(c.UserContext(), req.Token, req.MemberID, req.IdentifierKey, req.ValidatorType, establishment.ValidatorInput{
		VerificationCode: req.VerificationCode,
		GoogleIDToken:    req.GoogleIDToken,
		ExpectedNonce:    req.ExpectedNonce,
		ExternalOutcome:  req.ExternalOutcome,
		SimulateTempErr:  req.SimulateTempErr,
	})
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(task)
}

func (h *EstablishmentURLHandler) EnrollAuthenticator(c *fiber.Ctx) error {
	var req struct {
		Token    string `json:"token"`
		MemberID string `json:"member_id"`
		establishment.EnrollAuthenticatorInput
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.EnrollAuthenticatorByURL(c.UserContext(), req.Token, req.MemberID, req.EnrollAuthenticatorInput)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *EstablishmentURLHandler) AcceptTerms(c *fiber.Ctx) error {
	var req struct {
		Token    string `json:"token"`
		MemberID string `json:"member_id"`
		Version  string `json:"version"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	ta, err := h.svc.AcceptTermsByURL(c.UserContext(), req.Token, req.MemberID, req.Version)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(ta)
}

func (h *EstablishmentURLHandler) Complete(c *fiber.Ctx) error {
	var req struct {
		Token    string `json:"token"`
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, prog, err := h.svc.CompleteByURL(c.UserContext(), req.Token, req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"member": m, "progress": prog})
}

func (h *EstablishmentURLHandler) ResolveReestablishment(c *fiber.Ctx) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	prog, err := h.svc.ResolveReestablishmentToken(c.UserContext(), req.Token)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(prog)
}
