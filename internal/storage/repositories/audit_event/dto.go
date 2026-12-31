package audit_event

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveAuditEventDTO struct {
	ID           string
	CreatorID    *string
	MembershipID *string
	ResourceType string
	ResourceID   *string
	Operation    models.AuditOperation
	ActorType    models.ActorType
	ActorID      string
	Metadata     map[string]any
}

type AuditEventFilter struct {
	CreatorID    string
	MembershipID string
	Page         int
	Size         int
}

type AuditEventPaginationDTO = repositories.PaginationDTO[*models.AuditEvent]
