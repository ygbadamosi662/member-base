package member_credential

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

func (r *MemberCredentialRepository) savePostgres(ctx context.Context, dto SaveCredentialDTO) (*models.MemberAccessCredential, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	now := time.Now().UTC()

	var out models.MemberAccessCredential
	var typeStr string
	if err := exec.QueryRow(ctx, `
		INSERT INTO member_access_credentials (
			id, membership_id, member_id, credential_type, token_hash,
			issued_config_version, expires_at, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, membership_id, member_id, credential_type, token_hash,
			issued_config_version, expires_at, revoked_at, created_at
	`, id, dto.MembershipID, dto.MemberID, string(dto.CredentialType), dto.TokenHash,
		dto.IssuedConfigVersion, dto.ExpiresAt, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &typeStr, &out.TokenHash,
		&out.IssuedConfigVersion, &out.ExpiresAt, &out.RevokedAt, &out.CreatedAt,
	); err != nil {
		return nil, repositories.MapPGError("save member access credential", err)
	}
	out.CredentialType = models.CredentialType(typeStr)
	return &out, nil
}

func (r *MemberCredentialRepository) findByIDPostgres(ctx context.Context, id string) (*models.MemberAccessCredential, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberAccessCredential
	var typeStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, credential_type, token_hash,
			issued_config_version, expires_at, revoked_at, created_at
		FROM member_access_credentials WHERE id = $1
	`, id).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &typeStr, &out.TokenHash,
		&out.IssuedConfigVersion, &out.ExpiresAt, &out.RevokedAt, &out.CreatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find member credential by id", err)
	}
	out.CredentialType = models.CredentialType(typeStr)
	return &out, nil
}

func (r *MemberCredentialRepository) findByTokenHashPostgres(ctx context.Context, tokenHash string) (*models.MemberAccessCredential, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberAccessCredential
	var typeStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, credential_type, token_hash,
			issued_config_version, expires_at, revoked_at, created_at
		FROM member_access_credentials WHERE token_hash = $1
	`, tokenHash).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &typeStr, &out.TokenHash,
		&out.IssuedConfigVersion, &out.ExpiresAt, &out.RevokedAt, &out.CreatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find member credential by token hash", err)
	}
	out.CredentialType = models.CredentialType(typeStr)
	return &out, nil
}

func (r *MemberCredentialRepository) revokePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE member_access_credentials SET revoked_at = COALESCE(revoked_at, NOW()) WHERE id = $1
	`, id)
	if err != nil {
		return repositories.MapPGError("revoke member credential", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("revoke member credential: %w", models.ErrNotFound)
	}
	return nil
}
