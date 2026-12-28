package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
)

type APIKeyService struct {
	pool     *pgxpool.Pool
	projects *ProjectService
	keys     *repository.APIKeyRepo
	audits   *repository.AuditRepo
}

func NewAPIKeyService(pool *pgxpool.Pool, projects *ProjectService, keys *repository.APIKeyRepo, audits *repository.AuditRepo) *APIKeyService {
	return &APIKeyService{pool: pool, projects: projects, keys: keys, audits: audits}
}

func (s *APIKeyService) List(ctx context.Context, actor domain.Actor, slug string) ([]domain.ProjectAPIKey, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return nil, err
	}
	return s.keys.ListByProject(ctx, s.pool, project.ID)
}

func (s *APIKeyService) Create(ctx context.Context, actor domain.Actor, slug, name string, expiresAt *time.Time) (*domain.CreatedAPIKey, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, domain.NewValidationError("API key name must be between 1 and 120 characters", map[string]string{"name": "required"})
	}
	if expiresAt != nil && expiresAt.Before(time.Now().UTC()) {
		return nil, domain.NewValidationError("expiration timestamp must be in the future", map[string]string{"expiresAt": "must be future"})
	}

	rawSecret, prefix, hash, err := security.GenerateDeliveryAPIKey()
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err := s.keys.Create(ctx, tx, project.ID, name, prefix, hash, &actor.UserID, expiresAt)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "api_key.created", "project_api_key", created.ID.String(), map[string]any{
		"name": created.Name, "keyPrefix": created.KeyPrefix,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &domain.CreatedAPIKey{
		ProjectAPIKey: *created,
		Secret:        rawSecret,
	}, nil
}

func (s *APIKeyService) Revoke(ctx context.Context, actor domain.Actor, slug string, keyID uuid.UUID) error {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.keys.Revoke(ctx, tx, project.ID, keyID); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "api_key.revoked", "project_api_key", keyID.String(), nil, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AuthorizeDelivery validates delivery access for a target project.
// - If rawKey is supplied, it must be valid, active, unexpired, AND belong strictly to projectID (403 on project mismatch).
// - If rawKey is absent, access is allowed only when isPublicDelivery is true (401 otherwise).
func (s *APIKeyService) AuthorizeDelivery(ctx context.Context, projectID uuid.UUID, isPublicDelivery bool, rawKey string) error {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		if isPublicDelivery {
			return nil
		}
		return domain.ErrUnauthorized
	}

	key, err := s.keys.GetByHash(ctx, s.pool, security.SHA256Hex(rawKey))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	}
	if key.RevokedAt != nil {
		return domain.ErrUnauthorized
	}
	if key.ExpiresAt != nil && time.Now().UTC().After(*key.ExpiresAt) {
		return domain.ErrUnauthorized
	}
	if key.ProjectID != projectID {
		return domain.ErrForbidden
	}

	s.keys.TouchLastUsed(ctx, s.pool, key.ID)
	return nil
}
