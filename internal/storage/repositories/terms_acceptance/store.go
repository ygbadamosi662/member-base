package terms_acceptance

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type TermsAcceptanceStore interface {
	repositories.Saver[SaveTermsAcceptanceDTO, *models.MemberTermsAcceptance]
	HasAcceptedVersion(ctx context.Context, memberID, version string) (bool, error)
	ListByMember(ctx context.Context, memberID string) ([]*models.MemberTermsAcceptance, error)
}
