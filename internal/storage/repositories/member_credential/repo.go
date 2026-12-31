package member_credential

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ MemberCredentialStore = (*MemberCredentialRepository)(nil)

type MemberCredentialRepository struct {
	driver *storage.Driver
}

func NewMemberCredentialRepository(driver *storage.Driver) (*MemberCredentialRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &MemberCredentialRepository{driver: driver}, nil
}

func (r *MemberCredentialRepository) Save(ctx context.Context, dto SaveCredentialDTO) (*models.MemberAccessCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *MemberCredentialRepository) FindByID(ctx context.Context, id string) (*models.MemberAccessCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *MemberCredentialRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*models.MemberAccessCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByTokenHashPostgres(ctx, tokenHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByTokenHash")
	}
}

func (r *MemberCredentialRepository) FindByFilter(ctx context.Context, filter CredentialFilter) (*repositories.PaginationDTO[*models.MemberAccessCredential], error) {
	return &repositories.PaginationDTO[*models.MemberAccessCredential]{}, nil
}

func (r *MemberCredentialRepository) Update(ctx context.Context, _ SaveCredentialDTO) error {
	return nil
}

func (r *MemberCredentialRepository) Delete(ctx context.Context, id string) error {
	return r.Revoke(ctx, id)
}

func (r *MemberCredentialRepository) Revoke(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Revoke")
	}
}
