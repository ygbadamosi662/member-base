package reestablishment_token

import (
	"context"

	"member-base/internal/models"
)

type ReestablishmentTokenStore interface {
	RotateActiveToken(ctx context.Context, dto SaveReestablishmentTokenDTO) (*models.MemberReestablishmentToken, error)
	FindActiveByMember(ctx context.Context, memberID string) (*models.MemberReestablishmentToken, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*models.MemberReestablishmentToken, error)
	RevokeByMember(ctx context.Context, memberID string) error
}
