package authenticator_enrollment

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveEnrollmentDTO struct {
	ID                string
	MembershipID      string
	MemberID          string
	IdentifierKey     string
	AuthenticatorType models.AuthenticatorType
	Status            models.AuthenticatorEnrollmentStatus
	SecretMaterial    string
	ExternalSubject   string
	Version           int
}

type EnrollmentFilter struct {
	MemberID string
	Page     int
	Size     int
}

type EnrollmentPaginationDTO = repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment]
