package member

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ MemberStore = (*MemberRepository)(nil)

type MemberRepository struct {
	driver *storage.Driver
}

func NewMemberRepository(driver *storage.Driver) (*MemberRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &MemberRepository{driver: driver}, nil
}

func (r *MemberRepository) Save(ctx context.Context, dto SaveMemberDTO) (*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *MemberRepository) FindByID(ctx context.Context, id string) (*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id, false)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *MemberRepository) FindByIDForUpdate(ctx context.Context, id string) (*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id, true)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByIDForUpdate")
	}
}

func (r *MemberRepository) FindByFilter(ctx context.Context, filter MemberFilter) (*repositories.PaginationDTO[*models.Member], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *MemberRepository) ListAllByMembership(ctx context.Context, membershipID string, status models.MemberStatus, estState models.EstablishmentState) ([]*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listAllByMembershipPostgres(ctx, membershipID, status, estState)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListAllByMembership")
	}
}

func (r *MemberRepository) Update(ctx context.Context, dto SaveMemberDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *MemberRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deletePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *MemberRepository) MarkEstablished(ctx context.Context, id string) (*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.markEstablishedPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "MarkEstablished")
	}
}

func (r *MemberRepository) UpdateStatus(ctx context.Context, id string, status models.MemberStatus) (*models.Member, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateStatusPostgres(ctx, id, status)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "UpdateStatus")
	}
}
