package audit_event

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/storage/dbs"
	"member-base/internal/storage/repositories"
)

func (r *AuditEventRepository) savePostgres(ctx context.Context, dto SaveAuditEventDTO) (*models.AuditEvent, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	meta := models.SanitizeAuditMetadata(dto.Metadata)
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return nil, fmt.Errorf("marshal audit metadata: %w", err)
	}
	now := time.Now().UTC()

	if _, err := exec.Exec(ctx, `
		INSERT INTO audit_events (
			id, creator_id, membership_id, resource_type, resource_id,
			operation, actor_type, actor_id, metadata, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, id, dto.CreatorID, dto.MembershipID, dto.ResourceType, dto.ResourceID,
		string(dto.Operation), string(dto.ActorType), dto.ActorID, metaJSON, now); err != nil {
		return nil, repositories.MapPGError("insert audit event", err)
	}

	return &models.AuditEvent{
		ID:           id,
		CreatorID:    dto.CreatorID,
		MembershipID: dto.MembershipID,
		ResourceType: dto.ResourceType,
		ResourceID:   dto.ResourceID,
		Operation:    dto.Operation,
		ActorType:    dto.ActorType,
		ActorID:      dto.ActorID,
		Metadata:     meta,
		CreatedAt:    now,
	}, nil
}

func (r *AuditEventRepository) findByFilterPostgres(ctx context.Context, filter AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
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

	events, total, err := r.listByMembershipPostgres(ctx, filter.CreatorID, filter.MembershipID, size, offset)
	if err != nil {
		return nil, err
	}
	items := make([]*models.AuditEvent, 0, len(events))
	for i := range events {
		ev := events[i]
		items = append(items, &ev)
	}
	totalPages := int((int64(total) + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.AuditEvent]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      int64(total),
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

func (r *AuditEventRepository) listByMembershipPostgres(ctx context.Context, creatorID, membershipID string, limit, offset int) ([]models.AuditEvent, int, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, 0, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var total int
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_events WHERE creator_id = $1 AND membership_id = $2
	`, creatorID, membershipID).Scan(&total); err != nil {
		return nil, 0, repositories.MapPGError("count audit events", err)
	}

	rows, err := exec.Query(ctx, `
		SELECT id, creator_id, membership_id, resource_type, resource_id,
			operation, actor_type, actor_id, metadata, created_at
		FROM audit_events
		WHERE creator_id = $1 AND membership_id = $2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, creatorID, membershipID, limit, offset)
	if err != nil {
		return nil, 0, repositories.MapPGError("list audit events", err)
	}
	defer rows.Close()

	var out []models.AuditEvent
	for rows.Next() {
		var ev models.AuditEvent
		var op, actorType string
		var metaJSON []byte
		if err := rows.Scan(
			&ev.ID, &ev.CreatorID, &ev.MembershipID, &ev.ResourceType, &ev.ResourceID,
			&op, &actorType, &ev.ActorID, &metaJSON, &ev.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit event: %w", err)
		}
		ev.Operation = models.AuditOperation(op)
		ev.ActorType = models.ActorType(actorType)
		if len(metaJSON) > 0 {
			if err := json.Unmarshal(metaJSON, &ev.Metadata); err != nil {
				return nil, 0, fmt.Errorf("unmarshal audit metadata: %w", err)
			}
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit events: %w", err)
	}
	return out, total, nil
}
