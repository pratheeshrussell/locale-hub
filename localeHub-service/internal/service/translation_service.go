package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type TranslationService struct {
	pool         *pgxpool.Pool
	projects     *ProjectService
	locales      *repository.LocaleRepo
	translations *repository.TranslationRepo
	audits       *repository.AuditRepo
	maxJSONDepth int
}

func NewTranslationService(
	pool *pgxpool.Pool,
	projects *ProjectService,
	locales *repository.LocaleRepo,
	translations *repository.TranslationRepo,
	audits *repository.AuditRepo,
	maxJSONDepth int,
) *TranslationService {
	return &TranslationService{
		pool:         pool,
		projects:     projects,
		locales:      locales,
		translations: translations,
		audits:       audits,
		maxJSONDepth: maxJSONDepth,
	}
}

func (s *TranslationService) ListKeys(ctx context.Context, actor domain.Actor, slug string, filter domain.KeyListFilter) (*domain.KeyListResult, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	return s.translations.ListKeysPaginated(ctx, s.pool, project.ID, filter)
}

func (s *TranslationService) ListNamespaces(ctx context.Context, actor domain.Actor, slug string) ([]domain.NamespaceSummary, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	return s.translations.ListNamespaces(ctx, s.pool, project.ID)
}

func (s *TranslationService) CreateKey(
	ctx context.Context,
	actor domain.Actor,
	slug, key, description string,
	initialValues map[string]json.RawMessage,
) (*domain.TranslationKeyRow, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	namespace, err := domain.ValidateKeyPath(key, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}

	// Validate initial leaf values before opening tx.
	canonicalValues := make(map[string]json.RawMessage, len(initialValues))
	for locale, rawVal := range initialValues {
		canon, err := domain.CanonicalizeLeafJSON(rawVal, s.maxJSONDepth)
		if err != nil {
			return nil, err
		}
		canonicalValues[locale] = canon
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existingKeys, err := s.translations.ListAllKeyNames(ctx, tx, project.ID)
	if err != nil {
		return nil, err
	}
	if err := domain.CheckKeyPathConflict(existingKeys, key); err != nil {
		return nil, err
	}

	createdKey, err := s.translations.CreateKey(ctx, tx, project.ID, key, namespace, strings.TrimSpace(description))
	if err != nil {
		return nil, err
	}

	row := &domain.TranslationKeyRow{
		TranslationKey: *createdKey,
		Translations:   make(map[string]domain.TranslationValue),
	}

	if len(canonicalValues) > 0 {
		validLocales, err := s.locales.ListCodes(ctx, tx, project.ID)
		if err != nil {
			return nil, err
		}
		localeSet := make(map[string]bool, len(validLocales))
		for _, lc := range validLocales {
			localeSet[lc] = true
		}
		for lc, val := range canonicalValues {
			if !localeSet[lc] {
				return nil, domain.NewValidationError("unsupported locale "+lc, map[string]string{"locale": lc})
			}
			tv, err := s.translations.UpsertTranslationOptimistic(ctx, tx, project.ID, createdKey.ID, lc, val, 0, &actor.UserID)
			if err != nil {
				return nil, err
			}
			row.Translations[lc] = *tv
		}
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "key.created", "translation_key", createdKey.ID.String(), map[string]any{
		"key": createdKey.Key,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return row, nil
}

func (s *TranslationService) UpdateKey(
	ctx context.Context,
	actor domain.Actor,
	slug string,
	keyID uuid.UUID,
	newKey *string,
	newDescription *string,
	expectedVersion int,
) (*domain.TranslationKey, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := s.translations.GetKeyByID(ctx, tx, project.ID, keyID)
	if err != nil {
		return nil, err
	}

	targetKey := existing.Key
	targetNamespace := existing.Namespace
	if newKey != nil {
		trimmed := strings.TrimSpace(*newKey)
		if trimmed != existing.Key {
			ns, err := domain.ValidateKeyPath(trimmed, s.maxJSONDepth)
			if err != nil {
				return nil, err
			}
			allKeys, err := s.translations.ListAllKeyNames(ctx, tx, project.ID)
			if err != nil {
				return nil, err
			}
			filtered := make([]string, 0, len(allKeys))
			for _, k := range allKeys {
				if k != existing.Key {
					filtered = append(filtered, k)
				}
			}
			if err := domain.CheckKeyPathConflict(filtered, trimmed); err != nil {
				return nil, err
			}
			targetKey = trimmed
			targetNamespace = ns
		}
	}

	targetDesc := existing.Description
	if newDescription != nil {
		targetDesc = strings.TrimSpace(*newDescription)
	}

	updated, err := s.translations.UpdateKeyOptimistic(ctx, tx, project.ID, keyID, targetKey, targetNamespace, targetDesc, expectedVersion)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "key.updated", "translation_key", keyID.String(), map[string]any{
		"oldKey": existing.Key, "newKey": updated.Key,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *TranslationService) DeleteKey(ctx context.Context, actor domain.Actor, slug string, keyID uuid.UUID) error {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := s.translations.GetKeyByID(ctx, tx, project.ID, keyID)
	if err != nil {
		return err
	}
	if err := s.translations.DeleteKey(ctx, tx, project.ID, keyID); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "key.deleted", "translation_key", keyID.String(), map[string]any{
		"key": existing.Key,
	}, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *TranslationService) UpsertTranslation(
	ctx context.Context,
	actor domain.Actor,
	slug string,
	keyID uuid.UUID,
	localeCode string,
	rawValue json.RawMessage,
	expectedVersion int,
) (*domain.TranslationValue, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	if expectedVersion < 0 {
		return nil, domain.NewValidationError("expectedVersion must be >= 0", map[string]string{"expectedVersion": "invalid"})
	}
	canon, err := domain.CanonicalizeLeafJSON(rawValue, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := s.locales.GetByCode(ctx, tx, project.ID, localeCode); err != nil {
		return nil, err
	}
	if _, err := s.translations.GetKeyByID(ctx, tx, project.ID, keyID); err != nil {
		return nil, err
	}

	tv, err := s.translations.UpsertTranslationOptimistic(ctx, tx, project.ID, keyID, localeCode, canon, expectedVersion, &actor.UserID)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "translation.updated", "translation", tv.ID.String(), map[string]any{
		"keyId": keyID.String(), "locale": localeCode, "version": tv.Version,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tv, nil
}

func (s *TranslationService) DeleteTranslation(
	ctx context.Context,
	actor domain.Actor,
	slug string,
	keyID uuid.UUID,
	localeCode string,
	expectedVersion int,
) error {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.translations.DeleteTranslationOptimistic(ctx, tx, project.ID, keyID, localeCode, expectedVersion); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "translation.deleted", "translation", keyID.String()+":"+localeCode, map[string]any{
		"keyId": keyID.String(), "locale": localeCode,
	}, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *TranslationService) BulkSave(
	ctx context.Context,
	actor domain.Actor,
	slug string,
	items []domain.BulkTranslationItem,
) ([]domain.TranslationValue, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return []domain.TranslationValue{}, nil
	}
	if len(items) > 1000 {
		return nil, domain.NewValidationError("bulk update cannot exceed 1000 items", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	updated := make([]domain.TranslationValue, 0, len(items))
	for _, item := range items {
		if item.Delete {
			if err := s.translations.DeleteTranslationOptimistic(ctx, tx, project.ID, item.KeyID, item.LocaleCode, item.ExpectedVersion); err != nil {
				return nil, err
			}
			continue
		}
		canon, err := domain.CanonicalizeLeafJSON(item.Value, s.maxJSONDepth)
		if err != nil {
			return nil, err
		}
		tv, err := s.translations.UpsertTranslationOptimistic(ctx, tx, project.ID, item.KeyID, item.LocaleCode, canon, item.ExpectedVersion, &actor.UserID)
		if err != nil {
			return nil, err
		}
		updated = append(updated, *tv)
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "translation.bulk_updated", "project", project.ID.String(), map[string]any{
		"count": len(items),
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}
