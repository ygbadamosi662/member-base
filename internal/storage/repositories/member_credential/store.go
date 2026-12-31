package member_credential

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type MemberCredentialStore interface {
	repositories.BaseRepo[
		string,
		SaveCredentialDTO,
		CredentialFilter,
		*models.MemberAccessCredential,
	]

	FindByTokenHash(ctx context.Context, tokenHash string) (*models.MemberAccessCredential, error)
	Revoke(ctx context.Context, id string) error
}
