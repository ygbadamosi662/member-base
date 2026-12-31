package validation_task

import (
	"time"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveValidationTaskDTO struct {
	ID                   string
	MembershipID         string
	MemberID             string
	MemberIdentifierID   string
	IdentifierKey        string
	BoundNormalizedValue string
	ValidatorType        models.ValidatorType
	Status               models.ValidationTaskStatus
	AttemptCount         int
	LastErrorCode        string
	LastErrorMessage     string
	ChallengeHash        string
	ChallengeExpiresAt   *time.Time
}

type ValidationTaskFilter struct {
	MemberID           string
	MemberIdentifierID string
	Page               int
	Size               int
}

type ValidationTaskPaginationDTO = repositories.PaginationDTO[*models.IdentifierValidationTask]
