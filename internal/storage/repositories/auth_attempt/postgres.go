package auth_attempt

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

func (r *AuthAttemptRepository) savePostgres(ctx context.Context, dto SaveAttemptDTO) (*models.AuthenticationAttempt, error) {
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
		status = models.AuthAttemptInProgress
	}
	now := time.Now().UTC()

	var out models.AuthenticationAttempt
	var statusStr string
	if err := exec.QueryRow(ctx, `
		INSERT INTO member_authentication_attempts (
			id, membership_id, member_id, identifier_key, status, expires_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, membership_id, member_id, identifier_key, status, expires_at, completed_at, created_at, updated_at
	`, id, dto.MembershipID, dto.MemberID, dto.IdentifierKey, string(status), dto.ExpiresAt, now, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &statusStr,
		&out.ExpiresAt, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("save authentication attempt", err)
	}
	out.Status = models.AuthAttemptStatus(statusStr)
	return &out, nil
}

func (r *AuthAttemptRepository) findByIDPostgres(ctx context.Context, id string, forUpdate bool) (*models.AuthenticationAttempt, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	q := `
		SELECT id, membership_id, member_id, identifier_key, status, expires_at, completed_at, created_at, updated_at
		FROM member_authentication_attempts WHERE id = $1
	`
	if forUpdate {
		q += " FOR UPDATE"
	}

	var out models.AuthenticationAttempt
	var statusStr string
	if err := exec.QueryRow(ctx, q, id).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &statusStr,
		&out.ExpiresAt, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find authentication attempt", err)
	}
	out.Status = models.AuthAttemptStatus(statusStr)
	return &out, nil
}

func (r *AuthAttemptRepository) updateStatusPostgres(ctx context.Context, id string, status models.AuthAttemptStatus) (*models.AuthenticationAttempt, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.AuthenticationAttempt
	var statusStr string
	if err := exec.QueryRow(ctx, `
		UPDATE member_authentication_attempts
		SET status = $2::varchar,
			completed_at = CASE WHEN $2::varchar = 'succeeded' THEN COALESCE(completed_at, NOW()) ELSE completed_at END,
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, membership_id, member_id, identifier_key, status, expires_at, completed_at, created_at, updated_at
	`, id, string(status)).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.IdentifierKey, &statusStr,
		&out.ExpiresAt, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("update authentication attempt status", err)
	}
	out.Status = models.AuthAttemptStatus(statusStr)
	return &out, nil
}

func (r *AuthAttemptRepository) upsertTaskPostgres(ctx context.Context, dto SaveTaskDTO) (*models.AuthenticationTask, error) {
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
	var succeededAt *time.Time
	if dto.Status == models.AuthTaskSucceeded {
		succeededAt = &now
	}

	var out models.AuthenticationTask
	var authStr, statusStr string
	if err := exec.QueryRow(ctx, `
		INSERT INTO member_authentication_tasks (
			id, attempt_id, membership_id, member_id, dependency_membership_id,
			identifier_key, authenticator_type, status, challenge_hash, challenge_expires_at,
			attempt_count, last_error_code, succeeded_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (attempt_id, dependency_membership_id, identifier_key, authenticator_type) DO UPDATE SET
			status = EXCLUDED.status,
			challenge_hash = EXCLUDED.challenge_hash,
			challenge_expires_at = EXCLUDED.challenge_expires_at,
			attempt_count = EXCLUDED.attempt_count,
			last_error_code = EXCLUDED.last_error_code,
			succeeded_at = CASE WHEN EXCLUDED.status = 'succeeded' THEN COALESCE(member_authentication_tasks.succeeded_at, NOW()) ELSE NULL END,
			updated_at = NOW()
		RETURNING id, attempt_id, membership_id, member_id, dependency_membership_id,
			identifier_key, authenticator_type, status, challenge_hash, challenge_expires_at,
			attempt_count, last_error_code, succeeded_at, created_at, updated_at
	`, id, dto.AttemptID, dto.MembershipID, dto.MemberID, dto.DependencyMembershipID,
		dto.IdentifierKey, string(dto.AuthenticatorType), string(dto.Status), dto.ChallengeHash, dto.ChallengeExpiresAt,
		dto.AttemptCount, dto.LastErrorCode, succeededAt, now, now).Scan(
		&out.ID, &out.AttemptID, &out.MembershipID, &out.MemberID, &out.DependencyMembershipID,
		&out.IdentifierKey, &authStr, &statusStr, &out.ChallengeHash, &out.ChallengeExpiresAt,
		&out.AttemptCount, &out.LastErrorCode, &out.SucceededAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("upsert authentication task", err)
	}
	out.AuthenticatorType = models.AuthenticatorType(authStr)
	out.Status = models.AuthTaskStatus(statusStr)
	return &out, nil
}

func (r *AuthAttemptRepository) findTaskByIDPostgres(ctx context.Context, taskID string) (*models.AuthenticationTask, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.AuthenticationTask
	var authStr, statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, attempt_id, membership_id, member_id, dependency_membership_id,
			identifier_key, authenticator_type, status, challenge_hash, challenge_expires_at,
			attempt_count, last_error_code, succeeded_at, created_at, updated_at
		FROM member_authentication_tasks WHERE id = $1
	`, taskID).Scan(
		&out.ID, &out.AttemptID, &out.MembershipID, &out.MemberID, &out.DependencyMembershipID,
		&out.IdentifierKey, &authStr, &statusStr, &out.ChallengeHash, &out.ChallengeExpiresAt,
		&out.AttemptCount, &out.LastErrorCode, &out.SucceededAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find authentication task", err)
	}
	out.AuthenticatorType = models.AuthenticatorType(authStr)
	out.Status = models.AuthTaskStatus(statusStr)
	return &out, nil
}

func (r *AuthAttemptRepository) listTasksByAttemptPostgres(ctx context.Context, attemptID string) ([]models.AuthenticationTask, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, attempt_id, membership_id, member_id, dependency_membership_id,
			identifier_key, authenticator_type, status, challenge_hash, challenge_expires_at,
			attempt_count, last_error_code, succeeded_at, created_at, updated_at
		FROM member_authentication_tasks
		WHERE attempt_id = $1
		ORDER BY created_at ASC, identifier_key ASC
	`, attemptID)
	if err != nil {
		return nil, repositories.MapPGError("list authentication tasks", err)
	}
	defer rows.Close()

	var out []models.AuthenticationTask
	for rows.Next() {
		var t models.AuthenticationTask
		var authStr, statusStr string
		if err := rows.Scan(
			&t.ID, &t.AttemptID, &t.MembershipID, &t.MemberID, &t.DependencyMembershipID,
			&t.IdentifierKey, &authStr, &statusStr, &t.ChallengeHash, &t.ChallengeExpiresAt,
			&t.AttemptCount, &t.LastErrorCode, &t.SucceededAt, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan authentication task: %w", err)
		}
		t.AuthenticatorType = models.AuthenticatorType(authStr)
		t.Status = models.AuthTaskStatus(statusStr)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate authentication tasks: %w", err)
	}
	return out, nil
}

func (r *AuthAttemptRepository) deleteObsoletePendingTasksPostgres(ctx context.Context, attemptID string, keepTaskIDs []string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if len(keepTaskIDs) == 0 {
		if _, err := exec.Exec(ctx, `DELETE FROM member_authentication_tasks WHERE attempt_id = $1`, attemptID); err != nil {
			return repositories.MapPGError("clear obsolete auth tasks", err)
		}
		return nil
	}
	if _, err := exec.Exec(ctx, `
		DELETE FROM member_authentication_tasks
		WHERE attempt_id = $1 AND NOT (id = ANY($2))
	`, attemptID, keepTaskIDs); err != nil {
		return repositories.MapPGError("delete obsolete auth tasks", err)
	}
	return nil
}
