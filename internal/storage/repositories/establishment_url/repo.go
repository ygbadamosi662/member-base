package establishment_url

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ EstablishmentURLStore = (*EstablishmentURLRepository)(nil)

type EstablishmentURLRepository struct {
	driver *storage.Driver
}

func NewEstablishmentURLRepository(driver *storage.Driver) (*EstablishmentURLRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &EstablishmentURLRepository{driver: driver}, nil
}

func (r *EstablishmentURLRepository) Save(ctx context.Context, dto SaveEstablishmentURLDTO) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *EstablishmentURLRepository) FindByID(ctx context.Context, id string) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *EstablishmentURLRepository) FindByFilter(ctx context.Context, _ EstablishmentURLFilter) (*repositories.PaginationDTO[*models.MembershipEstablishmentURL], error) {
	return &repositories.PaginationDTO[*models.MembershipEstablishmentURL]{}, nil
}

func (r *EstablishmentURLRepository) Update(ctx context.Context, dto SaveEstablishmentURLDTO) error {
	_, err := r.UpdateStatus(ctx, dto.ID, dto.Status)
	return err
}

func (r *EstablishmentURLRepository) Delete(ctx context.Context, id string) error {
	_, err := r.UpdateStatus(ctx, id, models.EstablishmentURLRevoked)
	return err
}

func (r *EstablishmentURLRepository) FindCurrentByMembership(ctx context.Context, membershipID string) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findCurrentByMembershipPostgres(ctx, membershipID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindCurrentByMembership")
	}
}

func (r *EstablishmentURLRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByTokenHashPostgres(ctx, tokenHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByTokenHash")
	}
}

func (r *EstablishmentURLRepository) SupersedeAndCreate(ctx context.Context, dto SaveEstablishmentURLDTO) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.supersedeAndCreatePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "SupersedeAndCreate")
	}
}

func (r *EstablishmentURLRepository) UpdateStatus(ctx context.Context, id string, status models.EstablishmentURLStatus) (*models.MembershipEstablishmentURL, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateStatusPostgres(ctx, id, status)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "UpdateStatus")
	}
}
