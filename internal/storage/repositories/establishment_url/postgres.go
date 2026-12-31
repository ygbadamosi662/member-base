package establishment_url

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

func (r *EstablishmentURLRepository) savePostgres(ctx context.Context, dto SaveEstablishmentURLDTO) (*models.MembershipEstablishmentURL, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	status := dto.Status
	if status == "" {
		status = models.EstablishmentURLActive
	}
	now := time.Now().UTC()

	var out models.MembershipEstablishmentURL
	var statusStr string
	if err := exec.QueryRow(ctx, `
		INSERT INTO membership_establishment_urls (
			id, membership_id, creator_id, token_hash, status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, membership_id, creator_id, token_hash, status,
			disabled_at, revoked_at, superseded_at, created_at, updated_at
	`, id, dto.MembershipID, dto.CreatorID, dto.TokenHash, string(status), now, now).Scan(
		&out.ID, &out.MembershipID, &out.CreatorID, &out.TokenHash, &statusStr,
		&out.DisabledAt, &out.RevokedAt, &out.SupersededAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("save establishment url", err)
	}
	out.Status = models.EstablishmentURLStatus(statusStr)
	return &out, nil
}

func (r *EstablishmentURLRepository) findByIDPostgres(ctx context.Context, id string) (*models.MembershipEstablishmentURL, error) {
	return r.scanOne(ctx, `
		SELECT id, membership_id, creator_id, token_hash, status,
			disabled_at, revoked_at, superseded_at, created_at, updated_at
		FROM membership_establishment_urls WHERE id = $1
	`, id)
}

func (r *EstablishmentURLRepository) findCurrentByMembershipPostgres(ctx context.Context, membershipID string) (*models.MembershipEstablishmentURL, error) {
	return r.scanOne(ctx, `
		SELECT id, membership_id, creator_id, token_hash, status,
			disabled_at, revoked_at, superseded_at, created_at, updated_at
		FROM membership_establishment_urls
		WHERE membership_id = $1 AND status IN ('active', 'disabled')
	`, membershipID)
}

func (r *EstablishmentURLRepository) findByTokenHashPostgres(ctx context.Context, tokenHash string) (*models.MembershipEstablishmentURL, error) {
	return r.scanOne(ctx, `
		SELECT id, membership_id, creator_id, token_hash, status,
			disabled_at, revoked_at, superseded_at, created_at, updated_at
		FROM membership_establishment_urls
		WHERE token_hash = $1
	`, tokenHash)
}

func (r *EstablishmentURLRepository) supersedeAndCreatePostgres(ctx context.Context, dto SaveEstablishmentURLDTO) (*models.MembershipEstablishmentURL, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `
		UPDATE membership_establishment_urls
		SET status = 'superseded', superseded_at = NOW(), updated_at = NOW()
		WHERE membership_id = $1 AND status IN ('active', 'disabled')
	`, dto.MembershipID); err != nil {
		return nil, repositories.MapPGError("supersede current establishment url", err)
	}

	dto.Status = models.EstablishmentURLActive
	return r.savePostgres(ctx, dto)
}

func (r *EstablishmentURLRepository) updateStatusPostgres(ctx context.Context, id string, status models.EstablishmentURLStatus) (*models.MembershipEstablishmentURL, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MembershipEstablishmentURL
	var statusStr string
	if err := exec.QueryRow(ctx, `
		UPDATE membership_establishment_urls
		SET status = $2::varchar,
			disabled_at = CASE WHEN $2::varchar = 'disabled' THEN COALESCE(disabled_at, NOW()) WHEN $2::varchar = 'active' THEN NULL ELSE disabled_at END,
			revoked_at = CASE WHEN $2::varchar = 'revoked' THEN COALESCE(revoked_at, NOW()) ELSE revoked_at END,
			superseded_at = CASE WHEN $2::varchar = 'superseded' THEN COALESCE(superseded_at, NOW()) ELSE superseded_at END,
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, membership_id, creator_id, token_hash, status,
			disabled_at, revoked_at, superseded_at, created_at, updated_at
	`, id, string(status)).Scan(
		&out.ID, &out.MembershipID, &out.CreatorID, &out.TokenHash, &statusStr,
		&out.DisabledAt, &out.RevokedAt, &out.SupersededAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("update establishment url status", err)
	}
	out.Status = models.EstablishmentURLStatus(statusStr)
	return &out, nil
}

func (r *EstablishmentURLRepository) scanOne(ctx context.Context, query string, arg string) (*models.MembershipEstablishmentURL, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MembershipEstablishmentURL
	var statusStr string
	if err := exec.QueryRow(ctx, query, arg).Scan(
		&out.ID, &out.MembershipID, &out.CreatorID, &out.TokenHash, &statusStr,
		&out.DisabledAt, &out.RevokedAt, &out.SupersededAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find establishment url", err)
	}
	out.Status = models.EstablishmentURLStatus(statusStr)
	return &out, nil
}
