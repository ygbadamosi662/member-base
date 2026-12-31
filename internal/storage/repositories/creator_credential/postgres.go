package creator_credential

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

func (r *CreatorCredentialRepository) savePostgres(ctx context.Context, dto SaveCreatorCredentialDTO) (*models.CreatorCredential, error) {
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

	var cred models.CreatorCredential
	err := exec.QueryRow(ctx, `
		INSERT INTO creator_credentials (id, creator_id, name, key_prefix, key_hash, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, creator_id, name, key_prefix, key_hash, revoked_at, last_used_at, created_at
	`, id, dto.CreatorID, dto.Name, dto.KeyPrefix, dto.KeyHash, now).Scan(
		&cred.ID, &cred.CreatorID, &cred.Name, &cred.KeyPrefix, &cred.KeyHash,
		&cred.RevokedAt, &cred.LastUsedAt, &cred.CreatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save creator credential", err)
	}
	return &cred, nil
}

func (r *CreatorCredentialRepository) findByIDPostgres(ctx context.Context, id string) (*models.CreatorCredential, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var cred models.CreatorCredential
	err := exec.QueryRow(ctx, `
		SELECT id, creator_id, name, key_prefix, key_hash, revoked_at, last_used_at, created_at
		FROM creator_credentials
		WHERE id = $1
	`, id).Scan(
		&cred.ID, &cred.CreatorID, &cred.Name, &cred.KeyPrefix, &cred.KeyHash,
		&cred.RevokedAt, &cred.LastUsedAt, &cred.CreatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("find creator credential by id", err)
	}
	return &cred, nil
}

func (r *CreatorCredentialRepository) findByPrefixPostgres(ctx context.Context, prefix string) (*models.CreatorCredential, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var cred models.CreatorCredential
	err := exec.QueryRow(ctx, `
		SELECT id, creator_id, name, key_prefix, key_hash, revoked_at, last_used_at, created_at
		FROM creator_credentials
		WHERE key_prefix = $1
	`, prefix).Scan(
		&cred.ID, &cred.CreatorID, &cred.Name, &cred.KeyPrefix, &cred.KeyHash,
		&cred.RevokedAt, &cred.LastUsedAt, &cred.CreatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("find creator credential by prefix", err)
	}
	return &cred, nil
}

func (r *CreatorCredentialRepository) findByFilterPostgres(ctx context.Context, filter CreatorCredentialFilter) (*repositories.PaginationDTO[*models.CreatorCredential], error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	size := filter.Size
	if size <= 0 {
		size = 50
	}
	if size > 100 {
		size = 100
	}
	offset := (page - 1) * size

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM creator_credentials WHERE creator_id = $1
	`, filter.CreatorID).Scan(&total); err != nil {
		return nil, repositories.MapPGError("count creator credentials", err)
	}

	rows, err := exec.Query(ctx, `
		SELECT id, creator_id, name, key_prefix, key_hash, revoked_at, last_used_at, created_at
		FROM creator_credentials
		WHERE creator_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, filter.CreatorID, size, offset)
	if err != nil {
		return nil, repositories.MapPGError("list creator credentials", err)
	}
	defer rows.Close()

	var items []*models.CreatorCredential
	for rows.Next() {
		var cred models.CreatorCredential
		if err := rows.Scan(
			&cred.ID, &cred.CreatorID, &cred.Name, &cred.KeyPrefix, &cred.KeyHash,
			&cred.RevokedAt, &cred.LastUsedAt, &cred.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan creator credential: %w", err)
		}
		items = append(items, &cred)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate creator credentials: %w", err)
	}

	totalPages := int((total + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.CreatorCredential]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      total,
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

func (r *CreatorCredentialRepository) updatePostgres(ctx context.Context, dto SaveCreatorCredentialDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `UPDATE creator_credentials SET name = $2 WHERE id = $1`, dto.ID, dto.Name)
	if err != nil {
		return repositories.MapPGError("update creator credential", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update creator credential: %w", models.ErrNotFound)
	}
	return nil
}

func (r *CreatorCredentialRepository) revokePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE creator_credentials SET revoked_at = COALESCE(revoked_at, NOW()) WHERE id = $1
	`, id)
	if err != nil {
		return repositories.MapPGError("revoke creator credential", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("revoke creator credential: %w", models.ErrNotFound)
	}
	return nil
}

func (r *CreatorCredentialRepository) touchLastUsedPostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `UPDATE creator_credentials SET last_used_at = NOW() WHERE id = $1`, id); err != nil {
		return repositories.MapPGError("touch creator credential last_used_at", err)
	}
	return nil
}
