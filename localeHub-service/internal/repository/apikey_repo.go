package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"locale-hub/internal/domain"
)

type APIKeyRepo struct{}

func NewAPIKeyRepo() *APIKeyRepo { return &APIKeyRepo{} }

func (r *APIKeyRepo) Create(ctx context.Context, db DBTX, projectID uuid.UUID, name, prefix, keyHash string, createdBy *uuid.UUID, expiresAt *time.Time) (*domain.ProjectAPIKey, error) {
	var k domain.ProjectAPIKey
	err := db.QueryRow(ctx, `
		INSERT INTO project_api_keys (project_id, name, key_prefix, key_hash, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, project_id, name, key_prefix, key_hash, created_by, last_used_at, expires_at, revoked_at, created_at
	`, projectID, name, prefix, keyHash, createdBy, expiresAt).Scan(
		&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.CreatedBy, &k.LastUsedAt, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create api key: %w", err)
	}
	return &k, nil
}

func (r *APIKeyRepo) ListByProject(ctx context.Context, db DBTX, projectID uuid.UUID) ([]domain.ProjectAPIKey, error) {
	rows, err := db.Query(ctx, `
		SELECT id, project_id, name, key_prefix, key_hash, created_by, last_used_at, expires_at, revoked_at, created_at
		FROM project_api_keys
		WHERE project_id = $1
		ORDER BY created_at DESC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProjectAPIKey, 0)
	for rows.Next() {
		var k domain.ProjectAPIKey
		if err := rows.Scan(&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.CreatedBy, &k.LastUsedAt, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *APIKeyRepo) GetByHash(ctx context.Context, db DBTX, keyHash string) (*domain.ProjectAPIKey, error) {
	var k domain.ProjectAPIKey
	err := db.QueryRow(ctx, `
		SELECT id, project_id, name, key_prefix, key_hash, created_by, last_used_at, expires_at, revoked_at, created_at
		FROM project_api_keys
		WHERE key_hash = $1
	`, keyHash).Scan(
		&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.CreatedBy, &k.LastUsedAt, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get api key by hash: %w", err)
	}
	return &k, nil
}

func (r *APIKeyRepo) TouchLastUsed(ctx context.Context, db DBTX, id uuid.UUID) {
	_, _ = db.Exec(ctx, `UPDATE project_api_keys SET last_used_at = now() WHERE id = $1`, id)
}

func (r *APIKeyRepo) Revoke(ctx context.Context, db DBTX, projectID, keyID uuid.UUID) error {
	tag, err := db.Exec(ctx, `
		UPDATE project_api_keys SET revoked_at = now()
		WHERE id = $1 AND project_id = $2 AND revoked_at IS NULL
	`, keyID, projectID)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
