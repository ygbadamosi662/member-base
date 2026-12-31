package terms_acceptance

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

func (r *TermsAcceptanceRepository) savePostgres(ctx context.Context, dto SaveTermsAcceptanceDTO) (*models.MemberTermsAcceptance, error) {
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

	var out models.MemberTermsAcceptance
	err := exec.QueryRow(ctx, `
		INSERT INTO member_terms_acceptances (id, membership_id, member_id, terms_version, accepted_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (member_id, terms_version) DO UPDATE SET terms_version = EXCLUDED.terms_version
		RETURNING id, membership_id, member_id, terms_version, accepted_at
	`, id, dto.MembershipID, dto.MemberID, dto.TermsVersion, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.TermsVersion, &out.AcceptedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save terms acceptance", err)
	}
	return &out, nil
}

func (r *TermsAcceptanceRepository) hasAcceptedPostgres(ctx context.Context, memberID, version string) (bool, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return false, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var exists bool
	if err := exec.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM member_terms_acceptances WHERE member_id = $1 AND terms_version = $2)
	`, memberID, version).Scan(&exists); err != nil {
		return false, repositories.MapPGError("check terms acceptance", err)
	}
	return exists, nil
}

func (r *TermsAcceptanceRepository) listByMemberPostgres(ctx context.Context, memberID string) ([]*models.MemberTermsAcceptance, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, member_id, terms_version, accepted_at
		FROM member_terms_acceptances
		WHERE member_id = $1
		ORDER BY accepted_at DESC
	`, memberID)
	if err != nil {
		return nil, repositories.MapPGError("list terms acceptances", err)
	}
	defer rows.Close()

	var out []*models.MemberTermsAcceptance
	for rows.Next() {
		var ta models.MemberTermsAcceptance
		if err := rows.Scan(&ta.ID, &ta.MembershipID, &ta.MemberID, &ta.TermsVersion, &ta.AcceptedAt); err != nil {
			return nil, fmt.Errorf("scan terms acceptance: %w", err)
		}
		out = append(out, &ta)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate terms acceptances: %w", err)
	}
	return out, nil
}
