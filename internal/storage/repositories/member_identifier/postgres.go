package member_identifier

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

func (r *MemberIdentifierRepository) savePostgres(ctx context.Context, dto SaveMemberIdentifierDTO) (*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	ver := dto.Version
	if ver <= 0 {
		ver = 1
	}
	now := time.Now().UTC()

	var out models.MemberIdentifier
	var catStr, stateStr string
	err := exec.QueryRow(ctx, `
		INSERT INTO member_identifiers (
			id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
	`, id, dto.MembershipID, dto.MemberID, dto.IdentifierKey, string(dto.Category), dto.CountryCode,
		dto.NormalizedValue, dto.DisplayValue, string(dto.State), ver, dto.SupersedesID, now, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &catStr, &out.CountryCode,
		&out.NormalizedValue, &out.DisplayValue, &stateStr, &out.Version, &out.SupersedesID, &out.ReplacedAt,
		&out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save member identifier", err)
	}
	out.Category = models.IdentifierCategory(catStr)
	out.State = models.IdentifierState(stateStr)
	return &out, nil
}

func (r *MemberIdentifierRepository) findByIDPostgres(ctx context.Context, id string) (*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberIdentifier
	var catStr, stateStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
		FROM member_identifiers WHERE id = $1
	`, id).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &catStr, &out.CountryCode,
		&out.NormalizedValue, &out.DisplayValue, &stateStr, &out.Version, &out.SupersedesID, &out.ReplacedAt,
		&out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find member identifier by id", err)
	}
	out.Category = models.IdentifierCategory(catStr)
	out.State = models.IdentifierState(stateStr)
	return &out, nil
}

func (r *MemberIdentifierRepository) findByFilterPostgres(ctx context.Context, filter MemberIdentifierFilter) (*repositories.PaginationDTO[*models.MemberIdentifier], error) {
	items, err := r.listByMemberPostgres(ctx, filter.MemberID)
	if err != nil {
		return nil, err
	}
	return &repositories.PaginationDTO[*models.MemberIdentifier]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      int64(len(items)),
			TotalPages: 1,
			Page:       1,
			Size:       len(items),
		},
	}, nil
}

func (r *MemberIdentifierRepository) updatePostgres(ctx context.Context, dto SaveMemberIdentifierDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE member_identifiers
		SET country_code = $2, normalized_value = $3, display_value = $4, updated_at = NOW()
		WHERE id = $1
	`, dto.ID, dto.CountryCode, dto.NormalizedValue, dto.DisplayValue)
	if err != nil {
		return repositories.MapPGError("update member identifier", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update member identifier: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MemberIdentifierRepository) deletePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `DELETE FROM member_identifiers WHERE id = $1`, id)
	if err != nil {
		return repositories.MapPGError("delete member identifier", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete member identifier: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MemberIdentifierRepository) listByMemberPostgres(ctx context.Context, memberID string) ([]*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
		FROM member_identifiers
		WHERE member_id = $1
		ORDER BY identifier_key ASC, version DESC, created_at DESC
	`, memberID)
	if err != nil {
		return nil, repositories.MapPGError("list member identifiers", err)
	}
	defer rows.Close()

	var out []*models.MemberIdentifier
	for rows.Next() {
		var item models.MemberIdentifier
		var catStr, stateStr string
		if err := rows.Scan(
			&item.ID, &item.MembershipID, &item.MemberID, &item.IdentifierKey, &catStr, &item.CountryCode,
			&item.NormalizedValue, &item.DisplayValue, &stateStr, &item.Version, &item.SupersedesID, &item.ReplacedAt,
			&item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan member identifier: %w", err)
		}
		item.Category = models.IdentifierCategory(catStr)
		item.State = models.IdentifierState(stateStr)
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate member identifiers: %w", err)
	}
	return out, nil
}

func (r *MemberIdentifierRepository) findByMembershipAndValuePostgres(ctx context.Context, membershipID, identifierKey, normalizedValue string) (*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberIdentifier
	var catStr, stateStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
		FROM member_identifiers
		WHERE membership_id = $1 AND identifier_key = $2 AND normalized_value = $3
	`, membershipID, identifierKey, normalizedValue).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &catStr, &out.CountryCode,
		&out.NormalizedValue, &out.DisplayValue, &stateStr, &out.Version, &out.SupersedesID, &out.ReplacedAt,
		&out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find identifier in membership", err)
	}
	out.Category = models.IdentifierCategory(catStr)
	out.State = models.IdentifierState(stateStr)
	return &out, nil
}

func (r *MemberIdentifierRepository) findByMemberKeyStatePostgres(ctx context.Context, memberID, identifierKey string, state models.IdentifierState) (*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberIdentifier
	var catStr, stateStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
		FROM member_identifiers
		WHERE member_id = $1 AND identifier_key = $2 AND state = $3
	`, memberID, identifierKey, string(state)).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &catStr, &out.CountryCode,
		&out.NormalizedValue, &out.DisplayValue, &stateStr, &out.Version, &out.SupersedesID, &out.ReplacedAt,
		&out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find member identifier by state", err)
	}
	out.Category = models.IdentifierCategory(catStr)
	out.State = models.IdentifierState(stateStr)
	return &out, nil
}

func (r *MemberIdentifierRepository) discardPendingPostgres(ctx context.Context, memberID, identifierKey string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		DELETE FROM member_identifiers
		WHERE member_id = $1 AND identifier_key = $2 AND state = 'pending'
	`, memberID, identifierKey)
	if err != nil {
		return repositories.MapPGError("discard pending identifier", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("discard pending identifier: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MemberIdentifierRepository) promotePendingToCurrentPostgres(ctx context.Context, memberID, identifierKey, pendingID string) (*models.MemberIdentifier, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	// Move any existing current identifier to historical atomically
	var prevID *string
	var curID string
	err := exec.QueryRow(ctx, `
		UPDATE member_identifiers
		SET state = 'historical', replaced_at = NOW(), updated_at = NOW()
		WHERE member_id = $1 AND identifier_key = $2 AND state = 'current'
		RETURNING id
	`, memberID, identifierKey).Scan(&curID)
	if err == nil {
		prevID = &curID
	}

	var out models.MemberIdentifier
	var catStr, stateStr string
	if err := exec.QueryRow(ctx, `
		UPDATE member_identifiers
		SET state = 'current',
			supersedes_id = COALESCE(supersedes_id, $3),
			updated_at = NOW()
		WHERE id = $1 AND member_id = $2 AND state = 'pending'
		RETURNING id, membership_id, member_id, identifier_key, category, country_code,
			normalized_value, display_value, state, version, supersedes_id, replaced_at, created_at, updated_at
	`, pendingID, memberID, prevID).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &catStr, &out.CountryCode,
		&out.NormalizedValue, &out.DisplayValue, &stateStr, &out.Version, &out.SupersedesID, &out.ReplacedAt,
		&out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("promote pending identifier to current", err)
	}
	out.Category = models.IdentifierCategory(catStr)
	out.State = models.IdentifierState(stateStr)
	return &out, nil
}

func (r *MemberIdentifierRepository) discoverEstablishedByValuePostgres(ctx context.Context, identifierKey, normalizedValue string) ([]models.DiscoveryMembershipMatch, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT ms.id, ms.name, ms.description, mi.state
		FROM member_identifiers mi
		JOIN members m ON m.id = mi.member_id
		JOIN memberships ms ON ms.id = mi.membership_id
		WHERE mi.identifier_key = $1
		  AND mi.normalized_value = $2
		  AND mi.state IN ('current', 'historical')
		  AND m.deleted_at IS NULL
		  AND m.establishment_state = 'established'
		  AND ms.deleted_at IS NULL
		ORDER BY ms.created_at ASC
	`, identifierKey, normalizedValue)
	if err != nil {
		return nil, repositories.MapPGError("discover memberships by identifier", err)
	}
	defer rows.Close()

	var matches []models.DiscoveryMembershipMatch
	for rows.Next() {
		var m models.DiscoveryMembershipMatch
		var idState string
		if err := rows.Scan(&m.MembershipID, &m.MembershipName, &m.Description, &idState); err != nil {
			return nil, fmt.Errorf("scan discovery match: %w", err)
		}
		if idState == string(models.IdentifierStateHistorical) {
			m.MatchType = models.DiscoveryMatchHistorical
			m.ResultCode = models.AuthCodeOutdatedIdentifier
		} else {
			m.MatchType = models.DiscoveryMatchCurrent
		}
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate discovery matches: %w", err)
	}
	return matches, nil
}
