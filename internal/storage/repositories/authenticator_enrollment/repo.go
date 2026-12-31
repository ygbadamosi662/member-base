package authenticator_enrollment

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ AuthenticatorEnrollmentStore = (*AuthenticatorEnrollmentRepository)(nil)

type AuthenticatorEnrollmentRepository struct {
	driver *storage.Driver
}

func NewAuthenticatorEnrollmentRepository(driver *storage.Driver) (*AuthenticatorEnrollmentRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &AuthenticatorEnrollmentRepository{driver: driver}, nil
}

func (r *AuthenticatorEnrollmentRepository) Save(ctx context.Context, dto SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *AuthenticatorEnrollmentRepository) FindByID(ctx context.Context, id string) (*models.MemberAuthenticatorEnrollment, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *AuthenticatorEnrollmentRepository) FindByFilter(ctx context.Context, filter EnrollmentFilter) (*repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment], error) {
	items, err := r.ListByMember(ctx, filter.MemberID)
	if err != nil {
		return nil, err
	}
	return &repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment]{
		Items: items,
		Meta:  repositories.PaginationMeta{Total: int64(len(items)), TotalPages: 1, Page: 1, Size: len(items)},
	}, nil
}

func (r *AuthenticatorEnrollmentRepository) Update(ctx context.Context, dto SaveEnrollmentDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *AuthenticatorEnrollmentRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *AuthenticatorEnrollmentRepository) ListByMember(ctx context.Context, memberID string) ([]*models.MemberAuthenticatorEnrollment, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByMemberPostgres(ctx, memberID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListByMember")
	}
}

func (r *AuthenticatorEnrollmentRepository) FindEnrolled(ctx context.Context, memberID, identifierKey string, authType models.AuthenticatorType) (*models.MemberAuthenticatorEnrollment, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findEnrolledPostgres(ctx, memberID, identifierKey, authType)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindEnrolled")
	}
}

func (r *AuthenticatorEnrollmentRepository) ReplaceEnrolled(ctx context.Context, dto SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.replaceEnrolledPostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ReplaceEnrolled")
	}
}
