package member_identifier

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ MemberIdentifierStore = (*MemberIdentifierRepository)(nil)

type MemberIdentifierRepository struct {
	driver *storage.Driver
}

func NewMemberIdentifierRepository(driver *storage.Driver) (*MemberIdentifierRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &MemberIdentifierRepository{driver: driver}, nil
}

func (r *MemberIdentifierRepository) Save(ctx context.Context, dto SaveMemberIdentifierDTO) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *MemberIdentifierRepository) FindByID(ctx context.Context, id string) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *MemberIdentifierRepository) FindByFilter(ctx context.Context, filter MemberIdentifierFilter) (*repositories.PaginationDTO[*models.MemberIdentifier], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *MemberIdentifierRepository) Update(ctx context.Context, dto SaveMemberIdentifierDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *MemberIdentifierRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deletePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *MemberIdentifierRepository) ListByMember(ctx context.Context, memberID string) ([]*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByMemberPostgres(ctx, memberID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListByMember")
	}
}

func (r *MemberIdentifierRepository) FindByMembershipAndValue(ctx context.Context, membershipID, identifierKey, normalizedValue string) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByMembershipAndValuePostgres(ctx, membershipID, identifierKey, normalizedValue)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByMembershipAndValue")
	}
}

func (r *MemberIdentifierRepository) FindPendingByMemberAndKey(ctx context.Context, memberID, identifierKey string) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByMemberKeyStatePostgres(ctx, memberID, identifierKey, models.IdentifierStatePending)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindPendingByMemberAndKey")
	}
}

func (r *MemberIdentifierRepository) FindCurrentByMemberAndKey(ctx context.Context, memberID, identifierKey string) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByMemberKeyStatePostgres(ctx, memberID, identifierKey, models.IdentifierStateCurrent)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindCurrentByMemberAndKey")
	}
}

func (r *MemberIdentifierRepository) DiscardPending(ctx context.Context, memberID, identifierKey string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.discardPendingPostgres(ctx, memberID, identifierKey)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DiscardPending")
	}
}

func (r *MemberIdentifierRepository) PromotePendingToCurrent(ctx context.Context, memberID, identifierKey, pendingID string) (*models.MemberIdentifier, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.promotePendingToCurrentPostgres(ctx, memberID, identifierKey, pendingID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "PromotePendingToCurrent")
	}
}

func (r *MemberIdentifierRepository) DiscoverEstablishedByValue(ctx context.Context, identifierKey, normalizedValue string) ([]models.DiscoveryMembershipMatch, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.discoverEstablishedByValuePostgres(ctx, identifierKey, normalizedValue)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "DiscoverEstablishedByValue")
	}
}
