package creator_credential

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type CreatorCredentialStore interface {
	repositories.BaseRepo[
		string,
		SaveCreatorCredentialDTO,
		CreatorCredentialFilter,
		*models.CreatorCredential,
	]

	FindByPrefix(ctx context.Context, prefix string) (*models.CreatorCredential, error)
	Revoke(ctx context.Context, id string) error
	TouchLastUsed(ctx context.Context, id string) error
}
