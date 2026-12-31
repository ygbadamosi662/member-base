package validation_task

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

func (r *ValidationTaskRepository) upsertPostgres(ctx context.Context, dto SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) {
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
	var validatedAt *time.Time
	if dto.Status == models.ValidationTaskSucceeded {
		validatedAt = &now
	}

	var out models.IdentifierValidationTask
	var valTypeStr, statusStr string
	err := exec.QueryRow(ctx, `
		INSERT INTO identifier_validation_tasks (
			id, membership_id, member_id, member_identifier_id, identifier_key,
			bound_normalized_value, validator_type, status, attempt_count,
			last_error_code, last_error_message, challenge_hash, challenge_expires_at,
			validated_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (member_identifier_id, validator_type) DO UPDATE SET
			bound_normalized_value = EXCLUDED.bound_normalized_value,
			status = EXCLUDED.status,
			attempt_count = EXCLUDED.attempt_count,
			last_error_code = EXCLUDED.last_error_code,
			last_error_message = EXCLUDED.last_error_message,
			challenge_hash = EXCLUDED.challenge_hash,
			challenge_expires_at = EXCLUDED.challenge_expires_at,
			validated_at = CASE WHEN EXCLUDED.status = 'succeeded' THEN NOW() ELSE NULL END,
			updated_at = NOW()
		RETURNING id, membership_id, member_id, member_identifier_id, identifier_key,
			bound_normalized_value, validator_type, status, attempt_count,
			last_error_code, last_error_message, challenge_hash, challenge_expires_at,
			validated_at, created_at, updated_at
	`, id, dto.MembershipID, dto.MemberID, dto.MemberIdentifierID, dto.IdentifierKey,
		dto.BoundNormalizedValue, string(dto.ValidatorType), string(dto.Status), dto.AttemptCount,
		dto.LastErrorCode, dto.LastErrorMessage, dto.ChallengeHash, dto.ChallengeExpiresAt, validatedAt, now, now).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.MemberIdentifierID, &out.IdentifierKey,
		&out.BoundNormalizedValue, &valTypeStr, &statusStr, &out.AttemptCount,
		&out.LastErrorCode, &out.LastErrorMessage, &out.ChallengeHash, &out.ChallengeExpiresAt,
		&out.ValidatedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("upsert validation task", err)
	}
	out.ValidatorType = models.ValidatorType(valTypeStr)
	out.Status = models.ValidationTaskStatus(statusStr)
	return &out, nil
}

func (r *ValidationTaskRepository) findByIDPostgres(ctx context.Context, id string) (*models.IdentifierValidationTask, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var out models.IdentifierValidationTask
	var valTypeStr, statusStr string
	if err := exec.QueryRow(ctx, `
		SELECT id, membership_id, member_id, member_identifier_id, identifier_key,
			bound_normalized_value, validator_type, status, attempt_count,
			last_error_code, last_error_message, challenge_hash, challenge_expires_at,
			validated_at, created_at, updated_at
		FROM identifier_validation_tasks WHERE id = $1
	`, id).Scan(
		&out.ID, &out.MembershipID, &out.MemberID, &out.MemberIdentifierID, &out.IdentifierKey,
		&out.BoundNormalizedValue, &valTypeStr, &statusStr, &out.AttemptCount,
		&out.LastErrorCode, &out.LastErrorMessage, &out.ChallengeHash, &out.ChallengeExpiresAt,
		&out.ValidatedAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, repositories.MapPGError("find validation task by id", err)
	}
	out.ValidatorType = models.ValidatorType(valTypeStr)
	out.Status = models.ValidationTaskStatus(statusStr)
	return &out, nil
}

func (r *ValidationTaskRepository) listByMemberPostgres(ctx context.Context, memberID string) ([]*models.IdentifierValidationTask, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, member_id, member_identifier_id, identifier_key,
			bound_normalized_value, validator_type, status, attempt_count,
			last_error_code, last_error_message, challenge_hash, challenge_expires_at,
			validated_at, created_at, updated_at
		FROM identifier_validation_tasks
		WHERE member_id = $1
		ORDER BY identifier_key ASC, created_at ASC
	`, memberID)
	if err != nil {
		return nil, repositories.MapPGError("list validation tasks by member", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (r *ValidationTaskRepository) listByIdentifierPostgres(ctx context.Context, memberIdentifierID string) ([]*models.IdentifierValidationTask, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, member_id, member_identifier_id, identifier_key,
			bound_normalized_value, validator_type, status, attempt_count,
			last_error_code, last_error_message, challenge_hash, challenge_expires_at,
			validated_at, created_at, updated_at
		FROM identifier_validation_tasks
		WHERE member_identifier_id = $1
		ORDER BY created_at ASC
	`, memberIdentifierID)
	if err != nil {
		return nil, repositories.MapPGError("list validation tasks by identifier", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (r *ValidationTaskRepository) deletePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)
	if _, err := exec.Exec(ctx, `DELETE FROM identifier_validation_tasks WHERE id = $1`, id); err != nil {
		return repositories.MapPGError("delete validation task", err)
	}
	return nil
}

func (r *ValidationTaskRepository) deleteByIdentifierPostgres(ctx context.Context, memberIdentifierID string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)
	if _, err := exec.Exec(ctx, `DELETE FROM identifier_validation_tasks WHERE member_identifier_id = $1`, memberIdentifierID); err != nil {
		return repositories.MapPGError("delete validation tasks by identifier", err)
	}
	return nil
}

func scanTasks(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]*models.IdentifierValidationTask, error) {
	var out []*models.IdentifierValidationTask
	for rows.Next() {
		var t models.IdentifierValidationTask
		var valTypeStr, statusStr string
		if err := rows.Scan(
			&t.ID, &t.MembershipID, &t.MemberID, &t.MemberIdentifierID, &t.IdentifierKey,
			&t.BoundNormalizedValue, &valTypeStr, &statusStr, &t.AttemptCount,
			&t.LastErrorCode, &t.LastErrorMessage, &t.ChallengeHash, &t.ChallengeExpiresAt,
			&t.ValidatedAt, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan validation task: %w", err)
		}
		t.ValidatorType = models.ValidatorType(valTypeStr)
		t.Status = models.ValidationTaskStatus(statusStr)
		out = append(out, &t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate validation tasks: %w", err)
	}
	return out, nil
}
