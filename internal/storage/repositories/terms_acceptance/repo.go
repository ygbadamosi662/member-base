package terms_acceptance

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
)

var _ TermsAcceptanceStore = (*TermsAcceptanceRepository)(nil)

type TermsAcceptanceRepository struct {
	driver *storage.Driver
}

func NewTermsAcceptanceRepository(driver *storage.Driver) (*TermsAcceptanceRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &TermsAcceptanceRepository{driver: driver}, nil
}

func (r *TermsAcceptanceRepository) Save(ctx context.Context, dto SaveTermsAcceptanceDTO) (*models.MemberTermsAcceptance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *TermsAcceptanceRepository) HasAcceptedVersion(ctx context.Context, memberID, version string) (bool, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.hasAcceptedPostgres(ctx, memberID, version)
	default:
		return false, storage.NewUnsupportedDriverError(r.driver.Active, "HasAcceptedVersion")
	}
}

func (r *TermsAcceptanceRepository) ListByMember(ctx context.Context, memberID string) ([]*models.MemberTermsAcceptance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByMemberPostgres(ctx, memberID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListByMember")
	}
}
