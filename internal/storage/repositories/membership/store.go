package membership

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type MembershipStore interface {
	repositories.BaseRepo[
		string,
		SaveMembershipDTO,
		MembershipFilter,
		*models.Membership,
	]

	FindByIDIncludeDeleted(ctx context.Context, id string, includeDeleted bool) (*models.Membership, error)
	ListByCreator(ctx context.Context, creatorID string, limit, offset int) ([]models.Membership, int, error)
	Restore(ctx context.Context, id string) error

	ReplaceEstablishmentConfig(ctx context.Context, membershipID string, identifiers []models.IdentifierRequirement, deps []models.MembershipDependency) error
	GetEstablishmentConfig(ctx context.Context, membershipID string) (models.EstablishmentConfig, error)

	ReplaceAuthenticationConfig(ctx context.Context, membershipID string, auths []models.AuthenticatorRequirement) error
	GetAuthenticationConfig(ctx context.Context, membershipID string) (models.AuthenticationConfig, error)

	UpsertCredentialIssuanceConfig(ctx context.Context, cfg models.CredentialIssuanceConfig) error
	DeleteCredentialIssuanceConfig(ctx context.Context, membershipID string) error
	GetCredentialIssuanceConfig(ctx context.Context, membershipID string) (*models.CredentialIssuanceConfig, error)

	CreateTermsVersion(ctx context.Context, terms models.TermsVersion) error
	ListTermsVersions(ctx context.Context, membershipID string) ([]models.TermsVersion, error)
}
