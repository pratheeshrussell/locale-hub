package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"locale-hub/internal/domain"
)

type AuditRepo struct{}

func NewAuditRepo() *AuditRepo { return &AuditRepo{} }

func (r *AuditRepo) Record(
	ctx context.Context,
	db DBTX,
	projectID *uuid.UUID,
	actorType string,
	actorID *uuid.UUID,
	actorLabel, action, resourceType, resourceID string,
	metadata any,
	ipAddress string,
) error {
	metaBytes := []byte("{}")
	if metadata != nil {
		if b, err := json.Marshal(metadata); err == nil {
			metaBytes = b
		}
	}
	_, err := db.Exec(ctx, `
		INSERT INTO audit_logs (project_id, actor_type, actor_id, actor_label, action, resource_type, resource_id, metadata, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)
	`, projectID, actorType, actorID, actorLabel, action, resourceType, resourceID, string(metaBytes), ipAddress)
	if err != nil {
		return fmt.Errorf("record audit log: %w", err)
	}
	return nil
}

func (r *AuditRepo) List(ctx context.Context, db DBTX, projectID *uuid.UUID, action string, limit, offset int) ([]domain.AuditLog, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE ($1::uuid IS NULL OR project_id = $1)
		  AND ($2 = '' OR action = $2)
	`, projectID, action).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}

	rows, err := db.Query(ctx, `
		SELECT id, project_id, actor_type, actor_id, actor_label, action, resource_type, resource_id, metadata, ip_address, created_at
		FROM audit_logs
		WHERE ($1::uuid IS NULL OR project_id = $1)
		  AND ($2 = '' OR action = $2)
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4
	`, projectID, action, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AuditLog, 0)
	for rows.Next() {
		var a domain.AuditLog
		if err := rows.Scan(
			&a.ID, &a.ProjectID, &a.ActorType, &a.ActorID, &a.ActorLabel,
			&a.Action, &a.ResourceType, &a.ResourceID, &a.Metadata, &a.IPAddress, &a.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}
