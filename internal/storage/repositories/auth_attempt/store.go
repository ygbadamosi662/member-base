package auth_attempt

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type AuthAttemptStore interface {
	repositories.BaseRepo[
		string,
		SaveAttemptDTO,
		AttemptFilter,
		*models.AuthenticationAttempt,
	]

	FindByIDForUpdate(ctx context.Context, id string) (*models.AuthenticationAttempt, error)
	UpdateAttemptStatus(ctx context.Context, id string, status models.AuthAttemptStatus) (*models.AuthenticationAttempt, error)
	UpsertTask(ctx context.Context, dto SaveTaskDTO) (*models.AuthenticationTask, error)
	FindTaskByID(ctx context.Context, taskID string) (*models.AuthenticationTask, error)
	ListTasksByAttempt(ctx context.Context, attemptID string) ([]models.AuthenticationTask, error)
	DeleteObsoletePendingTasks(ctx context.Context, attemptID string, keepTaskIDs []string) error
}
