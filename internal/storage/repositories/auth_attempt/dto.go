package auth_attempt

import (
	"time"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveAttemptDTO struct {
	ID            string
	MembershipID  string
	MemberID      string
	IdentifierKey string
	Status        models.AuthAttemptStatus
	ExpiresAt     time.Time
}

type SaveTaskDTO struct {
	ID                     string
	AttemptID              string
	MembershipID           string
	MemberID               string
	DependencyMembershipID string
	IdentifierKey          string
	AuthenticatorType      models.AuthenticatorType
	Status                 models.AuthTaskStatus
	ChallengeHash          string
	ChallengeExpiresAt     *time.Time
	AttemptCount           int
	LastErrorCode          string
}

type AttemptFilter struct {
	MemberID string
	Page     int
	Size     int
}

type AttemptPaginationDTO = repositories.PaginationDTO[*models.AuthenticationAttempt]
