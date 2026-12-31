package reestablishment_token

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/storage"
)

var _ ReestablishmentTokenStore = (*ReestablishmentTokenRepository)(nil)

type ReestablishmentTokenRepository struct {
	driver *storage.Driver
}

func NewReestablishmentTokenRepository(driver *storage.Driver) (*ReestablishmentTokenRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &ReestablishmentTokenRepository{driver: driver}, nil
}

func (r *ReestablishmentTokenRepository) RotateActiveToken(ctx context.Context, dto SaveReestablishmentTokenDTO) (*models.MemberReestablishmentToken, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.rotateActiveTokenPostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "RotateActiveToken")
	}
}

func (r *ReestablishmentTokenRepository) FindActiveByMember(ctx context.Context, memberID string) (*models.MemberReestablishmentToken, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findActiveByMemberPostgres(ctx, memberID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindActiveByMember")
	}
}

func (r *ReestablishmentTokenRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*models.MemberReestablishmentToken, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByTokenHashPostgres(ctx, tokenHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByTokenHash")
	}
}

func (r *ReestablishmentTokenRepository) RevokeByMember(ctx context.Context, memberID string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokeByMemberPostgres(ctx, memberID)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "RevokeByMember")
	}
}
