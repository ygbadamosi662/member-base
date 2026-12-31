package creator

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

func (r *CreatorRepository) savePostgres(ctx context.Context, dto SaveCreatorDTO) (*models.Creator, error) {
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
		status = models.CreatorStatusActive
	}
	now := time.Now().UTC()

	var c models.Creator
	var statusStr string
	err := exec.QueryRow(ctx, `
		INSERT INTO creators (id, name, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, status, created_at, updated_at, deleted_at
	`, id, dto.Name, string(status), now, now).Scan(
		&c.ID, &c.Name, &statusStr, &c.CreatedAt, &c.UpdatedAt, &c.DeletedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save creator", err)
	}
	c.Status = models.CreatorStatus(statusStr)
	return &c, nil
}

func (r *CreatorRepository) findByIDPostgres(ctx context.Context, id string) (*models.Creator, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var c models.Creator
	var statusStr string
	err := exec.QueryRow(ctx, `
		SELECT id, name, status, created_at, updated_at, deleted_at
		FROM creators
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&c.ID, &c.Name, &statusStr, &c.CreatedAt, &c.UpdatedAt, &c.DeletedAt)
	if err != nil {
		return nil, repositories.MapPGError("find creator by id", err)
	}
	c.Status = models.CreatorStatus(statusStr)
	return &c, nil
}

func (r *CreatorRepository) findByFilterPostgres(ctx context.Context, filter CreatorFilter) (*repositories.PaginationDTO[*models.Creator], error) {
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
		size = 20
	}
	if size > 100 {
		size = 100
	}
	offset := (page - 1) * size

	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*) FROM creators WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		return nil, repositories.MapPGError("count creators", err)
	}

	rows, err := exec.Query(ctx, `
		SELECT id, name, status, created_at, updated_at, deleted_at
		FROM creators
		WHERE deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, size, offset)
	if err != nil {
		return nil, repositories.MapPGError("find creators", err)
	}
	defer rows.Close()

	var items []*models.Creator
	for rows.Next() {
		var c models.Creator
		var statusStr string
		if err := rows.Scan(&c.ID, &c.Name, &statusStr, &c.CreatedAt, &c.UpdatedAt, &c.DeletedAt); err != nil {
			return nil, fmt.Errorf("scan creator: %w", err)
		}
		c.Status = models.CreatorStatus(statusStr)
		items = append(items, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate creators: %w", err)
	}

	totalPages := int((total + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.Creator]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      total,
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

func (r *CreatorRepository) updatePostgres(ctx context.Context, dto SaveCreatorDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE creators SET name = $2, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL
	`, dto.ID, dto.Name)
	if err != nil {
		return repositories.MapPGError("update creator", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update creator: %w", models.ErrNotFound)
	}
	return nil
}

func (r *CreatorRepository) deletePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE creators SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return repositories.MapPGError("soft delete creator", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("soft delete creator: %w", models.ErrNotFound)
	}
	return nil
}
