package audit

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"member-base/internal/models"
	auditrepo "member-base/internal/storage/repositories/audit_event"
)

// Service records immutable business audit events.
type Service struct {
	store auditrepo.AuditEventStore
}

// NewService creates a new audit Service.
func NewService(store auditrepo.AuditEventStore) *Service {
	return &Service{store: store}
}

// Record persists an immutable audit event with sanitized metadata.
func (s *Service) Record(
	ctx context.Context,
	creatorID *string,
	membershipID *string,
	resourceType string,
	resourceID *string,
	op models.AuditOperation,
	actorType models.ActorType,
	actorID string,
	metadata map[string]any,
) error {
	if _, err := s.store.Save(ctx, auditrepo.SaveAuditEventDTO{
		ID:           uuid.NewString(),
		CreatorID:    creatorID,
		MembershipID: membershipID,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Operation:    op,
		ActorType:    actorType,
		ActorID:      actorID,
		Metadata:     models.SanitizeAuditMetadata(metadata),
	}); err != nil {
		return fmt.Errorf("record audit event %s: %w", op, err)
	}
	return nil
}
