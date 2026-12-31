package audit_event

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ AuditEventStore = (*AuditEventRepository)(nil)

type AuditEventRepository struct {
	driver *storage.Driver
}

func NewAuditEventRepository(driver *storage.Driver) (*AuditEventRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &AuditEventRepository{driver: driver}, nil
}

func (r *AuditEventRepository) Save(ctx context.Context, dto SaveAuditEventDTO) (*models.AuditEvent, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *AuditEventRepository) FindByFilter(ctx context.Context, filter AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *AuditEventRepository) ListByMembership(ctx context.Context, creatorID, membershipID string, limit, offset int) ([]models.AuditEvent, int, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByMembershipPostgres(ctx, creatorID, membershipID, limit, offset)
	default:
		return nil, 0, storage.NewUnsupportedDriverError(r.driver.Active, "ListByMembership")
	}
}
