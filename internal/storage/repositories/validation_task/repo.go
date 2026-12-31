package validation_task

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ ValidationTaskStore = (*ValidationTaskRepository)(nil)

type ValidationTaskRepository struct {
	driver *storage.Driver
}

func NewValidationTaskRepository(driver *storage.Driver) (*ValidationTaskRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &ValidationTaskRepository{driver: driver}, nil
}

func (r *ValidationTaskRepository) Save(ctx context.Context, dto SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) {
	return r.UpsertTask(ctx, dto)
}

func (r *ValidationTaskRepository) UpsertTask(ctx context.Context, dto SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.upsertPostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "UpsertTask")
	}
}

func (r *ValidationTaskRepository) FindByID(ctx context.Context, id string) (*models.IdentifierValidationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *ValidationTaskRepository) FindByFilter(ctx context.Context, filter ValidationTaskFilter) (*repositories.PaginationDTO[*models.IdentifierValidationTask], error) {
	items, err := r.ListByMember(ctx, filter.MemberID)
	if err != nil {
		return nil, err
	}
	return &repositories.PaginationDTO[*models.IdentifierValidationTask]{
		Items: items,
		Meta:  repositories.PaginationMeta{Total: int64(len(items)), TotalPages: 1, Page: 1, Size: len(items)},
	}, nil
}

func (r *ValidationTaskRepository) Update(ctx context.Context, dto SaveValidationTaskDTO) error {
	_, err := r.UpsertTask(ctx, dto)
	return err
}

func (r *ValidationTaskRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deletePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *ValidationTaskRepository) ListByMember(ctx context.Context, memberID string) ([]*models.IdentifierValidationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByMemberPostgres(ctx, memberID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListByMember")
	}
}

func (r *ValidationTaskRepository) ListByIdentifier(ctx context.Context, memberIdentifierID string) ([]*models.IdentifierValidationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByIdentifierPostgres(ctx, memberIdentifierID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListByIdentifier")
	}
}

func (r *ValidationTaskRepository) DeleteByIdentifier(ctx context.Context, memberIdentifierID string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deleteByIdentifierPostgres(ctx, memberIdentifierID)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DeleteByIdentifier")
	}
}
