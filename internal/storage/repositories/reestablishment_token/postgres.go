package reestablishment_token

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/storage/dbs"
	"member-base/internal/storage/repositories"
)

func (r *ReestablishmentTokenRepository) rotateActiveTokenPostgres(ctx context.Context, dto SaveReestablishmentTokenDTO) (*models.MemberReestablishmentToken, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `
		UPDATE member_reestablishment_tokens
		SET status = 'revoked', revoked_at = NOW()
		WHERE member_id = $1 AND status = 'active'
	`, dto.MemberID); err != nil {
		return nil, repositories.MapPGError("revoke prior reestablishment token", err)
	}

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	now := time.Now().UTC()

	var out models.MemberReestablishmentToken
	var statusStr string
	if err := exec.QueryRow(ctx, `
		INSERT INTO member_reestablishment_tokens (id, membership_id, member_id, token_hash, status, created_at)
		VALUES ($1, $2, $3, $4, 'active', $5)
		RETURNING id, membership_id, member_id, token_hash, status, created_at, revoked_at
	`, id, dto.MembershipID, dto.MemberID, dto.TokenHash, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.TokenHash, &statusStr, &out.CreatedAt, &out.RevokedAt,
	); err != nil {
		return nil, repositories.MapPGError("insert reestablishment token", err)
	}
	out.Status = models.ReestablishmentTokenStatus(statusStr)
	return &out, nil
}

func (r *ReestablishmentTokenRepository) findActiveByMemberPostgres(ctx context.Context, memberID string) (*models.MemberReestablishmentToken, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberReestablishmentToken
	var statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, token_hash, status, created_at, revoked_at
		FROM member_reestablishment_tokens
		WHERE member_id = $1 AND status = 'active'
	`, memberID).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.TokenHash, &statusStr, &out.CreatedAt, &out.RevokedAt,
	); err != nil {
		return nil, repositories.MapPGError("find active reestablishment token", err)
	}
	out.Status = models.ReestablishmentTokenStatus(statusStr)
	return &out, nil
}

func (r *ReestablishmentTokenRepository) findByTokenHashPostgres(ctx context.Context, tokenHash string) (*models.MemberReestablishmentToken, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberReestablishmentToken
	var statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, token_hash, status, created_at, revoked_at
		FROM member_reestablishment_tokens
		WHERE token_hash = $1
	`, tokenHash).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.TokenHash, &statusStr, &out.CreatedAt, &out.RevokedAt,
	); err != nil {
		return nil, repositories.MapPGError("find reestablishment token by hash", err)
	}
	out.Status = models.ReestablishmentTokenStatus(statusStr)
	return &out, nil
}

func (r *ReestablishmentTokenRepository) revokeByMemberPostgres(ctx context.Context, memberID string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `
		UPDATE member_reestablishment_tokens
		SET status = 'revoked', revoked_at = NOW()
		WHERE member_id = $1 AND status = 'active'
	`, memberID); err != nil {
		return repositories.MapPGError("revoke reestablishment token", err)
	}
	return nil
}
