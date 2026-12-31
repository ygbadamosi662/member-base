package authenticator_enrollment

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

func (r *AuthenticatorEnrollmentRepository) savePostgres(ctx context.Context, dto SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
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
	var enrolledAt *time.Time
	if dto.Status == models.EnrollmentStatusEnrolled {
		enrolledAt = &now
	}

	var out models.MemberAuthenticatorEnrollment
	var authStr, statusStr string
	err := exec.QueryRow(ctx, `
		INSERT INTO member_authenticator_enrollments (
			id, membership_id, member_id, identifier_key, authenticator_type,
			status, secret_material, external_subject, version, enrolled_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, membership_id, member_id, identifier_key, authenticator_type,
			status, secret_material, external_subject, version, enrolled_at, created_at, updated_at
	`, id, dto.MembershipID, dto.MemberID, dto.IdentifierKey, string(dto.AuthenticatorType),
		string(dto.Status), dto.SecretMaterial, dto.ExternalSubject, ver, enrolledAt, now, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &authStr,
		&statusStr, &out.SecretMaterial, &out.ExternalSubject, &out.Version, &out.EnrolledAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save authenticator enrollment", err)
	}
	out.AuthenticatorType = models.AuthenticatorType(authStr)
	out.Status = models.AuthenticatorEnrollmentStatus(statusStr)
	return &out, nil
}

func (r *AuthenticatorEnrollmentRepository) findByIDPostgres(ctx context.Context, id string) (*models.MemberAuthenticatorEnrollment, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberAuthenticatorEnrollment
	var authStr, statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, identifier_key, authenticator_type,
			status, secret_material, external_subject, version, enrolled_at, created_at, updated_at
		FROM member_authenticator_enrollments WHERE id = $1
	`, id).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &authStr,
		&statusStr, &out.SecretMaterial, &out.ExternalSubject, &out.Version, &out.EnrolledAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find authenticator enrollment by id", err)
	}
	out.AuthenticatorType = models.AuthenticatorType(authStr)
	out.Status = models.AuthenticatorEnrollmentStatus(statusStr)
	return &out, nil
}

func (r *AuthenticatorEnrollmentRepository) findEnrolledPostgres(ctx context.Context, memberID, identifierKey string, authType models.AuthenticatorType) (*models.MemberAuthenticatorEnrollment, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.MemberAuthenticatorEnrollment
	var authStr, statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, identifier_key, authenticator_type,
			status, secret_material, external_subject, version, enrolled_at, created_at, updated_at
		FROM member_authenticator_enrollments
		WHERE member_id = $1 AND identifier_key = $2 AND authenticator_type = $3 AND status = 'enrolled'
	`, memberID, identifierKey, string(authType)).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &authStr,
		&statusStr, &out.SecretMaterial, &out.ExternalSubject, &out.Version, &out.EnrolledAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find enrolled authenticator", err)
	}
	out.AuthenticatorType = models.AuthenticatorType(authStr)
	out.Status = models.AuthenticatorEnrollmentStatus(statusStr)
	return &out, nil
}

func (r *AuthenticatorEnrollmentRepository) listByMemberPostgres(ctx context.Context, memberID string) ([]*models.MemberAuthenticatorEnrollment, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, member_id, identifier_key, authenticator_type,
			status, secret_material, external_subject, version, enrolled_at, created_at, updated_at
		FROM member_authenticator_enrollments
		WHERE member_id = $1
		ORDER BY identifier_key ASC, authenticator_type ASC, version DESC
	`, memberID)
	if err != nil {
		return nil, repositories.MapPGError("list authenticator enrollments", err)
	}
	defer rows.Close()

	var out []*models.MemberAuthenticatorEnrollment
	for rows.Next() {
		var item models.MemberAuthenticatorEnrollment
		var authStr, statusStr string
		if err := rows.Scan(
			&item.ID, &item.MembershipID, &item.MemberID, &item.IdentifierKey, &authStr,
			&statusStr, &item.SecretMaterial, &item.ExternalSubject, &item.Version, &item.EnrolledAt, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan authenticator enrollment: %w", err)
		}
		item.AuthenticatorType = models.AuthenticatorType(authStr)
		item.Status = models.AuthenticatorEnrollmentStatus(statusStr)
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate authenticator enrollments: %w", err)
	}
	return out, nil
}

func (r *AuthenticatorEnrollmentRepository) updatePostgres(ctx context.Context, dto SaveEnrollmentDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE member_authenticator_enrollments
		SET status = $2, secret_material = $3, external_subject = $4,
			enrolled_at = CASE WHEN $2 = 'enrolled' THEN COALESCE(enrolled_at, NOW()) ELSE enrolled_at END,
			updated_at = NOW()
		WHERE id = $1
	`, dto.ID, string(dto.Status), dto.SecretMaterial, dto.ExternalSubject)
	if err != nil {
		return repositories.MapPGError("update authenticator enrollment", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update authenticator enrollment: %w", models.ErrNotFound)
	}
	return nil
}

func (r *AuthenticatorEnrollmentRepository) revokePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE member_authenticator_enrollments SET status = 'revoked', updated_at = NOW() WHERE id = $1
	`, id)
	if err != nil {
		return repositories.MapPGError("revoke authenticator enrollment", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("revoke authenticator enrollment: %w", models.ErrNotFound)
	}
	return nil
}

func (r *AuthenticatorEnrollmentRepository) replaceEnrolledPostgres(ctx context.Context, dto SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var maxVer int
	if err := exec.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0)
		FROM member_authenticator_enrollments
		WHERE member_id = $1 AND identifier_key = $2 AND authenticator_type = $3
	`, dto.MemberID, dto.IdentifierKey, string(dto.AuthenticatorType)).Scan(&maxVer); err != nil {
		return nil, repositories.MapPGError("get max enrollment version", err)
	}

	if _, err := exec.Exec(ctx, `
		UPDATE member_authenticator_enrollments
		SET status = 'superseded', updated_at = NOW()
		WHERE member_id = $1 AND identifier_key = $2 AND authenticator_type = $3 AND status = 'enrolled'
	`, dto.MemberID, dto.IdentifierKey, string(dto.AuthenticatorType)); err != nil {
		return nil, repositories.MapPGError("supersede prior authenticator enrollment", err)
	}

	dto.Status = models.EnrollmentStatusEnrolled
	dto.Version = maxVer + 1
	return r.savePostgres(ctx, dto)
}
