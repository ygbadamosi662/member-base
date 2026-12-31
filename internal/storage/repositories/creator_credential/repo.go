package creator_credential

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ CreatorCredentialStore = (*CreatorCredentialRepository)(nil)

type CreatorCredentialRepository struct {
	driver *storage.Driver
}

func NewCreatorCredentialRepository(driver *storage.Driver) (*CreatorCredentialRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &CreatorCredentialRepository{driver: driver}, nil
}

func (r *CreatorCredentialRepository) Save(ctx context.Context, dto SaveCreatorCredentialDTO) (*models.CreatorCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *CreatorCredentialRepository) FindByID(ctx context.Context, id string) (*models.CreatorCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *CreatorCredentialRepository) FindByFilter(ctx context.Context, filter CreatorCredentialFilter) (*repositories.PaginationDTO[*models.CreatorCredential], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *CreatorCredentialRepository) Update(ctx context.Context, dto SaveCreatorCredentialDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *CreatorCredentialRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *CreatorCredentialRepository) FindByPrefix(ctx context.Context, prefix string) (*models.CreatorCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByPrefixPostgres(ctx, prefix)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByPrefix")
	}
}

func (r *CreatorCredentialRepository) Revoke(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Revoke")
	}
}

func (r *CreatorCredentialRepository) TouchLastUsed(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.touchLastUsedPostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "TouchLastUsed")
	}
}
