package validation_task

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type ValidationTaskStore interface {
	repositories.BaseRepo[
		string,
		SaveValidationTaskDTO,
		ValidationTaskFilter,
		*models.IdentifierValidationTask,
	]

	ListByMember(ctx context.Context, memberID string) ([]*models.IdentifierValidationTask, error)
	ListByIdentifier(ctx context.Context, memberIdentifierID string) ([]*models.IdentifierValidationTask, error)
	UpsertTask(ctx context.Context, dto SaveValidationTaskDTO) (*models.IdentifierValidationTask, error)
	DeleteByIdentifier(ctx context.Context, memberIdentifierID string) error
}
