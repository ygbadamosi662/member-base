package auth_attempt

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ AuthAttemptStore = (*AuthAttemptRepository)(nil)

type AuthAttemptRepository struct {
	driver *storage.Driver
}

func NewAuthAttemptRepository(driver *storage.Driver) (*AuthAttemptRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &AuthAttemptRepository{driver: driver}, nil
}

func (r *AuthAttemptRepository) Save(ctx context.Context, dto SaveAttemptDTO) (*models.AuthenticationAttempt, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *AuthAttemptRepository) FindByID(ctx context.Context, id string) (*models.AuthenticationAttempt, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id, false)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *AuthAttemptRepository) FindByIDForUpdate(ctx context.Context, id string) (*models.AuthenticationAttempt, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id, true)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByIDForUpdate")
	}
}

func (r *AuthAttemptRepository) FindByFilter(ctx context.Context, filter AttemptFilter) (*repositories.PaginationDTO[*models.AuthenticationAttempt], error) {
	return &repositories.PaginationDTO[*models.AuthenticationAttempt]{}, nil
}

func (r *AuthAttemptRepository) Update(ctx context.Context, dto SaveAttemptDTO) error {
	_, err := r.UpdateAttemptStatus(ctx, dto.ID, dto.Status)
	return err
}

func (r *AuthAttemptRepository) Delete(ctx context.Context, id string) error {
	_, err := r.UpdateAttemptStatus(ctx, id, models.AuthAttemptCancelled)
	return err
}

func (r *AuthAttemptRepository) UpdateAttemptStatus(ctx context.Context, id string, status models.AuthAttemptStatus) (*models.AuthenticationAttempt, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateStatusPostgres(ctx, id, status)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "UpdateAttemptStatus")
	}
}

func (r *AuthAttemptRepository) UpsertTask(ctx context.Context, dto SaveTaskDTO) (*models.AuthenticationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.upsertTaskPostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "UpsertTask")
	}
}

func (r *AuthAttemptRepository) FindTaskByID(ctx context.Context, taskID string) (*models.AuthenticationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findTaskByIDPostgres(ctx, taskID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindTaskByID")
	}
}

func (r *AuthAttemptRepository) ListTasksByAttempt(ctx context.Context, attemptID string) ([]models.AuthenticationTask, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listTasksByAttemptPostgres(ctx, attemptID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListTasksByAttempt")
	}
}

func (r *AuthAttemptRepository) DeleteObsoletePendingTasks(ctx context.Context, attemptID string, keepTaskIDs []string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deleteObsoletePendingTasksPostgres(ctx, attemptID, keepTaskIDs)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DeleteObsoletePendingTasks")
	}
}
