package member

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/establishment"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	memberrepo "member-base/internal/storage/repositories/member"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
)

// Service manages member retrieval, querying, and administrative lifecycle operations.
type Service struct {
	members     memberrepo.MemberStore
	identifiers idrepo.MemberIdentifierStore
	memberships membershiprepo.MembershipStore
	auditStore  auditrepo.AuditEventStore
	estSvc      *establishment.Service
	txMgr       repositories.TxManager
	audit       *audit.Service
}

// NewService creates a new member lifecycle Service.
func NewService(
	members memberrepo.MemberStore,
	identifiers idrepo.MemberIdentifierStore,
	memberships membershiprepo.MembershipStore,
	auditStore auditrepo.AuditEventStore,
	estSvc *establishment.Service,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
) *Service {
	return &Service{
		members:     members,
		identifiers: identifiers,
		memberships: memberships,
		auditStore:  auditStore,
		estSvc:      estSvc,
		txMgr:       txMgr,
		audit:       auditSvc,
	}
}

// GetMember retrieves an active (non-deleted) member owned by creatorID.
func (s *Service) GetMember(ctx context.Context, creatorID, memberID string) (*models.Member, error) {
	m, err := s.members.FindByID(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if m.CreatorID != creatorID {
		return nil, fmt.Errorf("member not found: %w", models.ErrNotFound)
	}
	return m, nil
}

// GetProgress lazily evaluates and returns the member's current establishment / re-establishment progress.
func (s *Service) GetProgress(ctx context.Context, creatorID, memberID string) (models.EstablishmentProgress, error) {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	return s.estSvc.EvaluateCompliance(ctx, m)
}

// ListIdentifiers returns all identifiers (current, pending, historical) for an owned member.
func (s *Service) ListIdentifiers(ctx context.Context, creatorID, memberID string) ([]*models.MemberIdentifier, error) {
	if _, err := s.GetMember(ctx, creatorID, memberID); err != nil {
		return nil, err
	}
	return s.identifiers.ListByMember(ctx, memberID)
}

// LookupByIdentifier finds a member in a membership by current or historical identifier.
// When matched via a historical identifier, IsHistoricalMatch is explicitly true.
func (s *Service) LookupByIdentifier(ctx context.Context, creatorID, membershipID, identifierKey, countryCode, value string) (models.MemberLookupResult, error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, membershipID, false)
	if err != nil {
		return models.MemberLookupResult{}, err
	}
	if ms.CreatorID != creatorID {
		return models.MemberLookupResult{}, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, membershipID)
	if err != nil {
		return models.MemberLookupResult{}, err
	}
	var matchedReq models.IdentifierRequirement
	found := false
	for _, r := range estCfg.Identifiers {
		if r.IdentifierKey == identifierKey {
			matchedReq = r
			found = true
			break
		}
	}
	if !found {
		return models.MemberLookupResult{}, fmt.Errorf("%w: identifier %q is not configured for this membership", models.ErrValidation, identifierKey)
	}

	_, norm, _, err := establishment.NormalizeForRequirement(matchedReq, countryCode, value)
	if err != nil {
		return models.MemberLookupResult{}, err
	}

	idRec, err := s.identifiers.FindByMembershipAndValue(ctx, membershipID, identifierKey, norm)
	if err != nil {
		return models.MemberLookupResult{}, err
	}
	m, err := s.members.FindByID(ctx, idRec.MemberID)
	if err != nil {
		return models.MemberLookupResult{}, err
	}

	return models.MemberLookupResult{
		Member:            *m,
		MatchedIdentifier: *idRec,
		IsHistoricalMatch: idRec.State == models.IdentifierStateHistorical,
	}, nil
}

// ListMembersFilter configures filtering, sorting, and pagination for listing members.
type ListMembersFilter struct {
	MembershipID         string
	Status               models.MemberStatus
	EstablishmentState   models.EstablishmentState
	NeedsReestablishment *bool
	SortBy               string
	SortOrder            string
	Page                 int
	Size                 int
}

// ListMembers lists members within a creator-owned membership.
// When NeedsReestablishment filter is set, it evaluates current compliance lazily rather than using stale flags.
func (s *Service) ListMembers(ctx context.Context, creatorID string, f ListMembersFilter) (*repositories.PaginationDTO[*models.Member], error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, f.MembershipID, false)
	if err != nil {
		return nil, err
	}
	if ms.CreatorID != creatorID {
		return nil, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}

	if f.NeedsReestablishment == nil {
		return s.members.FindByFilter(ctx, memberrepo.MemberFilter{
			MembershipID:       f.MembershipID,
			CreatorID:          creatorID,
			Status:             f.Status,
			EstablishmentState: f.EstablishmentState,
			SortBy:             f.SortBy,
			SortOrder:          f.SortOrder,
			Page:               f.Page,
			Size:               f.Size,
		})
	}

	all, err := s.members.ListAllByMembership(ctx, f.MembershipID, f.Status, f.EstablishmentState)
	if err != nil {
		return nil, err
	}

	var filtered []*models.Member
	for _, m := range all {
		prog, err := s.estSvc.EvaluateCompliance(ctx, m)
		if err != nil {
			return nil, err
		}
		if prog.NeedsReestablishment == *f.NeedsReestablishment {
			filtered = append(filtered, m)
		}
	}

	page := f.Page
	if page <= 0 {
		page = 1
	}
	size := f.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	total := int64(len(filtered))
	start := (page - 1) * size
	if start >= len(filtered) {
		filtered = nil
	} else {
		end := start + size
		if end > len(filtered) {
			end = len(filtered)
		}
		filtered = filtered[start:end]
	}
	totalPages := int((total + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.Member]{
		Items: filtered,
		Meta: repositories.PaginationMeta{
			Total:      total,
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

// SuspendMember administratively suspends a member (idempotent).
func (s *Service) SuspendMember(ctx context.Context, creatorID, memberID string) (*models.Member, error) {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, err
	}
	if m.Status == models.MemberStatusRevoked {
		return nil, fmt.Errorf("%w: cannot suspend a revoked member", models.ErrValidation)
	}
	if m.Status == models.MemberStatusSuspended {
		return m, nil
	}

	var updated *models.Member
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.members.UpdateStatus(txCtx, m.ID, models.MemberStatusSuspended)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpMemberSuspended, models.ActorTypeCreator, creatorID, map[string]any{
			"previous_status": string(m.Status),
			"new_status":      string(models.MemberStatusSuspended),
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// RestoreMember restores a suspended member, conditioned on satisfying the current membership configuration.
func (s *Service) RestoreMember(ctx context.Context, creatorID, memberID string) (*models.Member, error) {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, err
	}
	if m.Status == models.MemberStatusRevoked {
		return nil, fmt.Errorf("%w: cannot restore a revoked member", models.ErrValidation)
	}
	if m.Status == models.MemberStatusActive {
		return m, nil
	}

	// Restoration requires current establishment compliance when already established
	if m.EstablishmentState == models.EstablishmentStateEstablished {
		progress, err := s.estSvc.EvaluateCompliance(ctx, m)
		if err != nil {
			return nil, err
		}
		if !progress.AllSatisfied {
			return nil, fmt.Errorf("%w: suspended member must satisfy current establishment requirements before restoration", models.ErrValidation)
		}
	}

	var updated *models.Member
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.members.UpdateStatus(txCtx, m.ID, models.MemberStatusActive)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpMemberRestored, models.ActorTypeCreator, creatorID, map[string]any{
			"previous_status": string(m.Status),
			"new_status":      string(models.MemberStatusActive),
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// RevokeMember permanently revokes a member (idempotent).
func (s *Service) RevokeMember(ctx context.Context, creatorID, memberID string) (*models.Member, error) {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, err
	}
	if m.Status == models.MemberStatusRevoked {
		return m, nil
	}

	var updated *models.Member
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.members.UpdateStatus(txCtx, m.ID, models.MemberStatusRevoked)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpMemberRevoked, models.ActorTypeCreator, creatorID, map[string]any{
			"previous_status": string(m.Status),
			"new_status":      string(models.MemberStatusRevoked),
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// SoftDeleteMember soft-deletes a member record.
func (s *Service) SoftDeleteMember(ctx context.Context, creatorID, memberID string) error {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return err
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.members.Delete(txCtx, m.ID); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpMemberDeleted, models.ActorTypeCreator, creatorID, nil)
	})
}

// ListLifecycleHistory returns immutable audit events for an owned member's membership.
func (s *Service) ListLifecycleHistory(ctx context.Context, creatorID, memberID string, limit, offset int) ([]models.AuditEvent, int, error) {
	m, err := s.GetMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	all, total, err := s.auditStore.ListByMembership(ctx, creatorID, m.MembershipID, 100, 0)
	if err != nil {
		return nil, 0, err
	}
	var filtered []models.AuditEvent
	for _, ev := range all {
		if ev.ResourceID != nil && *ev.ResourceID == m.ID || ev.ActorID == m.ID {
			filtered = append(filtered, ev)
		}
	}
	_ = total
	return filtered, len(filtered), nil
}
