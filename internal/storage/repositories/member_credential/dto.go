package member_credential

import (
	"time"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveCredentialDTO struct {
	ID                  string
	MembershipID        string
	MemberID            string
	CredentialType      models.CredentialType
	TokenHash           string
	IssuedConfigVersion int64
	ExpiresAt           time.Time
}

type CredentialFilter struct {
	MemberID string
	Page     int
	Size     int
}

type CredentialPaginationDTO = repositories.PaginationDTO[*models.MemberAccessCredential]
