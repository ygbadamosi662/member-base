package member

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

func (r *MemberRepository) savePostgres(ctx context.Context, dto SaveMemberDTO) (*models.Member, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	estState := dto.EstablishmentState
	if estState == "" {
		estState = models.EstablishmentStatePending
	}
	status := dto.Status
	if status == "" {
		status = models.MemberStatusActive
	}
	now := time.Now().UTC()

	var m models.Member
	var estStr, statusStr string
	err := exec.QueryRow(ctx, `
		INSERT INTO members (id, membership_id, creator_id, establishment_state, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, membership_id, creator_id, establishment_state, status, established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
	`, id, dto.MembershipID, dto.CreatorID, string(estState), string(status), now, now).Scan(
		&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
		&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save member", err)
	}
	m.EstablishmentState = models.EstablishmentState(estStr)
	m.Status = models.MemberStatus(statusStr)
	return &m, nil
}

func (r *MemberRepository) findByIDPostgres(ctx context.Context, id string, forUpdate bool) (*models.Member, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	query := `
		SELECT id, membership_id, creator_id, establishment_state, status,
			established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
		FROM members
		WHERE id = $1 AND deleted_at IS NULL
	`
	if forUpdate {
		query += " FOR UPDATE"
	}

	var m models.Member
	var estStr, statusStr string
	if err := exec.QueryRow(ctx, query, id).Scan(
		&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
		&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	); err != nil {
		return nil, repositories.MapPGError("find member by id", err)
	}
	m.EstablishmentState = models.EstablishmentState(estStr)
	m.Status = models.MemberStatus(statusStr)
	return &m, nil
}

func (r *MemberRepository) findByFilterPostgres(ctx context.Context, filter MemberFilter) (*repositories.PaginationDTO[*models.Member], error) {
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

	where, args := buildMemberWhere(filter.MembershipID, filter.Status, filter.EstablishmentState)

	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*) FROM members `+where, args...).Scan(&total); err != nil {
		return nil, repositories.MapPGError("count members", err)
	}

	orderCol := "created_at"
	if filter.SortBy == "updated_at" {
		orderCol = "updated_at"
	}
	orderDir := "DESC"
	if strings.EqualFold(filter.SortOrder, "asc") {
		orderDir = "ASC"
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	query := fmt.Sprintf(`
		SELECT id, membership_id, creator_id, establishment_state, status,
			established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
		FROM members %s
		ORDER BY %s %s
		LIMIT $%d OFFSET $%d
	`, where, orderCol, orderDir, limitIdx, offsetIdx)
	args = append(args, size, offset)

	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, repositories.MapPGError("find members", err)
	}
	defer rows.Close()

	var items []*models.Member
	for rows.Next() {
		var m models.Member
		var estStr, statusStr string
		if err := rows.Scan(
			&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
			&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		m.EstablishmentState = models.EstablishmentState(estStr)
		m.Status = models.MemberStatus(statusStr)
		items = append(items, &m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}

	totalPages := int((total + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.Member]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      total,
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

func (r *MemberRepository) listAllByMembershipPostgres(ctx context.Context, membershipID string, status models.MemberStatus, estState models.EstablishmentState) ([]*models.Member, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	where, args := buildMemberWhere(membershipID, status, estState)
	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, creator_id, establishment_state, status,
			established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
		FROM members `+where+` ORDER BY created_at DESC`, args...)
	if err != nil {
		return nil, repositories.MapPGError("list all members", err)
	}
	defer rows.Close()

	var items []*models.Member
	for rows.Next() {
		var m models.Member
		var estStr, statusStr string
		if err := rows.Scan(
			&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
			&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		m.EstablishmentState = models.EstablishmentState(estStr)
		m.Status = models.MemberStatus(statusStr)
		items = append(items, &m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	return items, nil
}

func (r *MemberRepository) updatePostgres(ctx context.Context, dto SaveMemberDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE members SET establishment_state = $2, status = $3, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, dto.ID, string(dto.EstablishmentState), string(dto.Status))
	if err != nil {
		return repositories.MapPGError("update member", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update member: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MemberRepository) deletePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE members SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return repositories.MapPGError("soft delete member", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("soft delete member: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MemberRepository) markEstablishedPostgres(ctx context.Context, id string) (*models.Member, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var m models.Member
	var estStr, statusStr string
	err := exec.QueryRow(ctx, `
		UPDATE members
		SET establishment_state = 'established',
			established_at = COALESCE(established_at, NOW()),
			updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, membership_id, creator_id, establishment_state, status, established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
	`, id).Scan(
		&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
		&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("mark member established", err)
	}
	m.EstablishmentState = models.EstablishmentState(estStr)
	m.Status = models.MemberStatus(statusStr)
	return &m, nil
}

func (r *MemberRepository) updateStatusPostgres(ctx context.Context, id string, status models.MemberStatus) (*models.Member, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	query := `
		UPDATE members
		SET status = $2::varchar,
			suspended_at = CASE WHEN $2::varchar = 'suspended' THEN COALESCE(suspended_at, NOW()) WHEN $2::varchar = 'active' THEN NULL ELSE suspended_at END,
			revoked_at = CASE WHEN $2::varchar = 'revoked' THEN COALESCE(revoked_at, NOW()) ELSE revoked_at END,
			updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, membership_id, creator_id, establishment_state, status, established_at, suspended_at, revoked_at, created_at, updated_at, deleted_at
	`
	var m models.Member
	var estStr, statusStr string
	if err := exec.QueryRow(ctx, query, id, string(status)).Scan(
		&m.ID, &m.MembershipID, &m.CreatorID, &estStr, &statusStr,
		&m.EstablishedAt, &m.SuspendedAt, &m.RevokedAt, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	); err != nil {
		return nil, repositories.MapPGError("update member status", err)
	}
	m.EstablishmentState = models.EstablishmentState(estStr)
	m.Status = models.MemberStatus(statusStr)
	return &m, nil
}

func buildMemberWhere(membershipID string, status models.MemberStatus, estState models.EstablishmentState) (string, []any) {
	clauses := []string{"deleted_at IS NULL", "membership_id = $1"}
	args := []any{membershipID}
	if status != "" {
		args = append(args, string(status))
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if estState != "" {
		args = append(args, string(estState))
		clauses = append(clauses, fmt.Sprintf("establishment_state = $%d", len(args)))
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}
