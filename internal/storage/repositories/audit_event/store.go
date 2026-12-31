package audit_event

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

// AuditEventStore is an append-only store for immutable audit events.
type AuditEventStore interface {
	repositories.Saver[SaveAuditEventDTO, *models.AuditEvent]
	repositories.FinderByFilter[AuditEventFilter, *models.AuditEvent]
	ListByMembership(ctx context.Context, creatorID, membershipID string, limit, offset int) ([]models.AuditEvent, int, error)
}
