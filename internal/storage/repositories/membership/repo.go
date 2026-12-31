package membership

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
)

var _ MembershipStore = (*MembershipRepository)(nil)

type MembershipRepository struct {
	driver *storage.Driver
}

func NewMembershipRepository(driver *storage.Driver) (*MembershipRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &MembershipRepository{driver: driver}, nil
}

func (r *MembershipRepository) Save(ctx context.Context, dto SaveMembershipDTO) (*models.Membership, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *MembershipRepository) FindByID(ctx context.Context, id string) (*models.Membership, error) {
	return r.FindByIDIncludeDeleted(ctx, id, false)
}

func (r *MembershipRepository) FindByIDIncludeDeleted(ctx context.Context, id string, includeDeleted bool) (*models.Membership, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id, includeDeleted)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByIDIncludeDeleted")
	}
}

func (r *MembershipRepository) FindByFilter(ctx context.Context, filter MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *MembershipRepository) ListByCreator(ctx context.Context, creatorID string, limit, offset int) ([]models.Membership, int, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByCreatorPostgres(ctx, creatorID, limit, offset)
	default:
		return nil, 0, storage.NewUnsupportedDriverError(r.driver.Active, "ListByCreator")
	}
}

func (r *MembershipRepository) Update(ctx context.Context, dto SaveMembershipDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *MembershipRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deletePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *MembershipRepository) Restore(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.restorePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Restore")
	}
}

func (r *MembershipRepository) ReplaceEstablishmentConfig(ctx context.Context, membershipID string, identifiers []models.IdentifierRequirement, deps []models.MembershipDependency) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.replaceEstablishmentConfigPostgres(ctx, membershipID, identifiers, deps)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "ReplaceEstablishmentConfig")
	}
}

func (r *MembershipRepository) GetEstablishmentConfig(ctx context.Context, membershipID string) (models.EstablishmentConfig, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.getEstablishmentConfigPostgres(ctx, membershipID)
	default:
		return models.EstablishmentConfig{}, storage.NewUnsupportedDriverError(r.driver.Active, "GetEstablishmentConfig")
	}
}

func (r *MembershipRepository) ReplaceAuthenticationConfig(ctx context.Context, membershipID string, auths []models.AuthenticatorRequirement) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.replaceAuthenticationConfigPostgres(ctx, membershipID, auths)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "ReplaceAuthenticationConfig")
	}
}

func (r *MembershipRepository) GetAuthenticationConfig(ctx context.Context, membershipID string) (models.AuthenticationConfig, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.getAuthenticationConfigPostgres(ctx, membershipID)
	default:
		return models.AuthenticationConfig{}, storage.NewUnsupportedDriverError(r.driver.Active, "GetAuthenticationConfig")
	}
}

func (r *MembershipRepository) UpsertCredentialIssuanceConfig(ctx context.Context, cfg models.CredentialIssuanceConfig) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.upsertCredentialIssuanceConfigPostgres(ctx, cfg)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpsertCredentialIssuanceConfig")
	}
}

func (r *MembershipRepository) DeleteCredentialIssuanceConfig(ctx context.Context, membershipID string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deleteCredentialIssuanceConfigPostgres(ctx, membershipID)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DeleteCredentialIssuanceConfig")
	}
}

func (r *MembershipRepository) GetCredentialIssuanceConfig(ctx context.Context, membershipID string) (*models.CredentialIssuanceConfig, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.getCredentialIssuanceConfigPostgres(ctx, membershipID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "GetCredentialIssuanceConfig")
	}
}

func (r *MembershipRepository) CreateTermsVersion(ctx context.Context, terms models.TermsVersion) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createTermsVersionPostgres(ctx, terms)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateTermsVersion")
	}
}

func (r *MembershipRepository) ListTermsVersions(ctx context.Context, membershipID string) ([]models.TermsVersion, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listTermsVersionsPostgres(ctx, membershipID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListTermsVersions")
	}
}
