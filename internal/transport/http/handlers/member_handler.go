package handlers

import (
	"github.com/gofiber/fiber/v2"

	"member-base/internal/models"
	"member-base/internal/services/member"
)

// MemberHandler handles creator-authenticated member retrieval and lifecycle endpoints.
type MemberHandler struct {
	svc *member.Service
}

// NewMemberHandler creates a new MemberHandler.
func NewMemberHandler(svc *member.Service) *MemberHandler {
	return &MemberHandler{svc: svc}
}

func (h *MemberHandler) Get(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, err := h.svc.GetMember(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MemberHandler) LookupByIdentifier(c *fiber.Ctx) error {
	var req struct {
		MembershipID  string `json:"membership_id"`
		IdentifierKey string `json:"identifier_key"`
		CountryCode   string `json:"country_code"`
		Value         string `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	res, err := h.svc.LookupByIdentifier(c.UserContext(), CreatorID(c), req.MembershipID, req.IdentifierKey, req.CountryCode, req.Value)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *MemberHandler) List(c *fiber.Ctx) error {
	var req struct {
		MembershipID         string                    `json:"membership_id"`
		Status               models.MemberStatus       `json:"status"`
		EstablishmentState   models.EstablishmentState `json:"establishment_state"`
		NeedsReestablishment *bool                     `json:"needs_reestablishment"`
		SortBy               string                    `json:"sort_by"`
		SortOrder            string                    `json:"sort_order"`
		Page                 int                       `json:"page"`
		Size                 int                       `json:"size"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	page, err := h.svc.ListMembers(c.UserContext(), CreatorID(c), member.ListMembersFilter{
		MembershipID:         req.MembershipID,
		Status:               req.Status,
		EstablishmentState:   req.EstablishmentState,
		NeedsReestablishment: req.NeedsReestablishment,
		SortBy:               req.SortBy,
		SortOrder:            req.SortOrder,
		Page:                 req.Page,
		Size:                 req.Size,
	})
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(page)
}

func (h *MemberHandler) GetProgress(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	prog, err := h.svc.GetProgress(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(prog)
}

func (h *MemberHandler) ListIdentifiers(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	ids, err := h.svc.ListIdentifiers(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": ids})
}

func (h *MemberHandler) Suspend(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, err := h.svc.SuspendMember(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MemberHandler) Restore(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, err := h.svc.RestoreMember(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MemberHandler) Revoke(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	m, err := h.svc.RevokeMember(c.UserContext(), CreatorID(c), req.MemberID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *MemberHandler) SoftDelete(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	if err := h.svc.SoftDeleteMember(c.UserContext(), CreatorID(c), req.MemberID); err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *MemberHandler) ListLifecycleHistory(c *fiber.Ctx) error {
	var req struct {
		MemberID string `json:"member_id"`
		Limit    int    `json:"limit"`
		Offset   int    `json:"offset"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "Invalid JSON request body"})
	}
	items, total, err := h.svc.ListLifecycleHistory(c.UserContext(), CreatorID(c), req.MemberID, req.Limit, req.Offset)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items, "total": total})
}
