package authenticator_enrollment

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type AuthenticatorEnrollmentStore interface {
	repositories.BaseRepo[
		string,
		SaveEnrollmentDTO,
		EnrollmentFilter,
		*models.MemberAuthenticatorEnrollment,
	]

	ListByMember(ctx context.Context, memberID string) ([]*models.MemberAuthenticatorEnrollment, error)
	FindEnrolled(ctx context.Context, memberID, identifierKey string, authType models.AuthenticatorType) (*models.MemberAuthenticatorEnrollment, error)
	ReplaceEnrolled(ctx context.Context, dto SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error)
}
