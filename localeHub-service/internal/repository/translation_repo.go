package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"locale-hub/internal/domain"
)

type TranslationRepo struct{}

func NewTranslationRepo() *TranslationRepo { return &TranslationRepo{} }

func (r *TranslationRepo) CreateKey(ctx context.Context, db DBTX, projectID uuid.UUID, key, namespace, description string) (*domain.TranslationKey, error) {
	var k domain.TranslationKey
	err := db.QueryRow(ctx, `
		INSERT INTO translation_keys (project_id, key, namespace, description)
		VALUES ($1, $2, $3, $4)
		RETURNING id, project_id, key, namespace, description, version, created_at, updated_at
	`, projectID, key, namespace, description).Scan(
		&k.ID, &k.ProjectID, &k.Key, &k.Namespace, &k.Description, &k.Version, &k.CreatedAt, &k.UpdatedAt,
	)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, domain.NewConflictError("key_exists", fmt.Sprintf("translation key %q already exists", key), nil)
		}
		return nil, fmt.Errorf("create translation key: %w", err)
	}
	return &k, nil
}

func (r *TranslationRepo) GetKeyByID(ctx context.Context, db DBTX, projectID, keyID uuid.UUID) (*domain.TranslationKey, error) {
	var k domain.TranslationKey
	err := db.QueryRow(ctx, `
		SELECT id, project_id, key, namespace, description, version, created_at, updated_at
		FROM translation_keys WHERE id = $1 AND project_id = $2
	`, keyID, projectID).Scan(
		&k.ID, &k.ProjectID, &k.Key, &k.Namespace, &k.Description, &k.Version, &k.CreatedAt, &k.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get translation key: %w", err)
	}
	return &k, nil
}

func (r *TranslationRepo) ListAllKeyNames(ctx context.Context, db DBTX, projectID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT key FROM translation_keys WHERE project_id = $1`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list key names: %w", err)
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *TranslationRepo) ListAllKeysMap(ctx context.Context, db DBTX, projectID uuid.UUID) (map[string]domain.TranslationKey, error) {
	rows, err := db.Query(ctx, `
		SELECT id, project_id, key, namespace, description, version, created_at, updated_at
		FROM translation_keys WHERE project_id = $1
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list all keys map: %w", err)
	}
	defer rows.Close()

	out := make(map[string]domain.TranslationKey)
	for rows.Next() {
		var k domain.TranslationKey
		if err := rows.Scan(&k.ID, &k.ProjectID, &k.Key, &k.Namespace, &k.Description, &k.Version, &k.CreatedAt, &k.UpdatedAt); err != nil {
			return nil, err
		}
		out[k.Key] = k
	}
	return out, rows.Err()
}

func (r *TranslationRepo) UpdateKeyOptimistic(ctx context.Context, db DBTX, projectID, keyID uuid.UUID, newKey, namespace, description string, expectedVersion int) (*domain.TranslationKey, error) {
	var k domain.TranslationKey
	var err error
	if expectedVersion > 0 {
		err = db.QueryRow(ctx, `
			UPDATE translation_keys
			SET key = $3, namespace = $4, description = $5, version = version + 1, updated_at = now()
			WHERE id = $1 AND project_id = $2 AND version = $6
			RETURNING id, project_id, key, namespace, description, version, created_at, updated_at
		`, keyID, projectID, newKey, namespace, description, expectedVersion).Scan(
			&k.ID, &k.ProjectID, &k.Key, &k.Namespace, &k.Description, &k.Version, &k.CreatedAt, &k.UpdatedAt,
		)
	} else {
		err = db.QueryRow(ctx, `
			UPDATE translation_keys
			SET key = $3, namespace = $4, description = $5, version = version + 1, updated_at = now()
			WHERE id = $1 AND project_id = $2
			RETURNING id, project_id, key, namespace, description, version, created_at, updated_at
		`, keyID, projectID, newKey, namespace, description).Scan(
			&k.ID, &k.ProjectID, &k.Key, &k.Namespace, &k.Description, &k.Version, &k.CreatedAt, &k.UpdatedAt,
		)
	}
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, domain.NewConflictError("key_exists", fmt.Sprintf("translation key %q already exists", newKey), nil)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			current, getErr := r.GetKeyByID(ctx, db, projectID, keyID)
			if getErr == nil {
				return nil, domain.NewConflictError("version_conflict", "translation key was modified by another user", current)
			}
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update translation key: %w", err)
	}
	return &k, nil
}

func (r *TranslationRepo) DeleteKey(ctx context.Context, db DBTX, projectID, keyID uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM translation_keys WHERE id = $1 AND project_id = $2`, keyID, projectID)
	if err != nil {
		return fmt.Errorf("delete translation key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *TranslationRepo) DeleteKeysWithoutTranslations(ctx context.Context, db DBTX, projectID uuid.UUID, keyIDs []uuid.UUID) (int64, error) {
	if len(keyIDs) == 0 {
		return 0, nil
	}
	tag, err := db.Exec(ctx, `
		DELETE FROM translation_keys tk
		WHERE tk.project_id = $1
		  AND tk.id = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM translations t WHERE t.translation_key_id = tk.id)
	`, projectID, keyIDs)
	if err != nil {
		return 0, fmt.Errorf("prune empty keys: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *TranslationRepo) ClearProjectDrafts(ctx context.Context, db DBTX, projectID uuid.UUID) error {
	if _, err := db.Exec(ctx, `DELETE FROM translations WHERE project_id = $1`, projectID); err != nil {
		return fmt.Errorf("clear translations: %w", err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM translation_keys WHERE project_id = $1`, projectID); err != nil {
		return fmt.Errorf("clear translation keys: %w", err)
	}
	return nil
}

func (r *TranslationRepo) ListKeysPaginated(ctx context.Context, db DBTX, projectID uuid.UUID, filter domain.KeyListFilter) (*domain.KeyListResult, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	conds := []string{"tk.project_id = $1"}
	args := []any{projectID}
	argIdx := 2

	if filter.Namespace != "" {
		if filter.Namespace == "__root__" {
			conds = append(conds, "tk.namespace = ''")
		} else {
			conds = append(conds, fmt.Sprintf("(tk.namespace = $%d OR tk.key LIKE $%d)", argIdx, argIdx+1))
			args = append(args, filter.Namespace, filter.Namespace+".%")
			argIdx += 2
		}
	}

	if q := strings.TrimSpace(filter.Search); q != "" {
		pattern := "%" + q + "%"
		conds = append(conds, fmt.Sprintf(`(
			tk.key ILIKE $%d
			OR tk.description ILIKE $%d
			OR EXISTS (
				SELECT 1 FROM translations t
				WHERE t.translation_key_id = tk.id AND t.value::text ILIKE $%d
			)
		)`, argIdx, argIdx, argIdx))
		args = append(args, pattern)
		argIdx++
	}

	if filter.MissingOnly {
		if filter.MissingLocale != "" {
			conds = append(conds, fmt.Sprintf(`NOT EXISTS (
				SELECT 1 FROM translations t
				WHERE t.translation_key_id = tk.id AND t.locale_code = $%d
			)`, argIdx))
			args = append(args, filter.MissingLocale)
			argIdx++
		} else {
			conds = append(conds, `(
				SELECT COUNT(*) FROM translations t WHERE t.translation_key_id = tk.id
			) < (
				SELECT COUNT(*) FROM project_locales pl WHERE pl.project_id = tk.project_id
			)`)
		}
	}

	whereClause := strings.Join(conds, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM translation_keys tk WHERE " + whereClause
	if err := db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count translation keys: %w", err)
	}

	offset := (page - 1) * limit
	dataSQL := fmt.Sprintf(`
		SELECT tk.id, tk.project_id, tk.key, tk.namespace, tk.description, tk.version, tk.created_at, tk.updated_at
		FROM translation_keys tk
		WHERE %s
		ORDER BY tk.key ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	dataArgs := append(append([]any{}, args...), limit, offset)

	rows, err := db.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		return nil, fmt.Errorf("list translation keys: %w", err)
	}
	defer rows.Close()

	items := make([]domain.TranslationKeyRow, 0)
	keyIDs := make([]uuid.UUID, 0)
	indexByID := make(map[uuid.UUID]int)

	for rows.Next() {
		var row domain.TranslationKeyRow
		if err := rows.Scan(
			&row.ID, &row.ProjectID, &row.Key, &row.Namespace, &row.Description,
			&row.Version, &row.CreatedAt, &row.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan translation key: %w", err)
		}
		row.Translations = make(map[string]domain.TranslationValue)
		indexByID[row.ID] = len(items)
		keyIDs = append(keyIDs, row.ID)
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(keyIDs) > 0 {
		tRows, err := db.Query(ctx, `
			SELECT id, project_id, translation_key_id, locale_code, value, version, updated_by, updated_at
			FROM translations
			WHERE project_id = $1 AND translation_key_id = ANY($2)
		`, projectID, keyIDs)
		if err != nil {
			return nil, fmt.Errorf("load translations for page: %w", err)
		}
		defer tRows.Close()

		for tRows.Next() {
			var tv domain.TranslationValue
			if err := tRows.Scan(
				&tv.ID, &tv.ProjectID, &tv.TranslationKeyID, &tv.LocaleCode,
				&tv.Value, &tv.Version, &tv.UpdatedBy, &tv.UpdatedAt,
			); err != nil {
				return nil, fmt.Errorf("scan translation value: %w", err)
			}
			if idx, ok := indexByID[tv.TranslationKeyID]; ok {
				items[idx].Translations[tv.LocaleCode] = tv
			}
		}
		if err := tRows.Err(); err != nil {
			return nil, err
		}
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &domain.KeyListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (r *TranslationRepo) ListNamespaces(ctx context.Context, db DBTX, projectID uuid.UUID) ([]domain.NamespaceSummary, error) {
	rows, err := db.Query(ctx, `
		WITH locale_total AS (
			SELECT COUNT(*)::int AS cnt FROM project_locales WHERE project_id = $1
		),
		key_counts AS (
			SELECT
				tk.id,
				tk.namespace,
				COUNT(t.id)::int AS translated_cnt
			FROM translation_keys tk
			LEFT JOIN translations t ON t.translation_key_id = tk.id
			WHERE tk.project_id = $1
			GROUP BY tk.id, tk.namespace
		)
		SELECT
			kc.namespace,
			COUNT(*)::int AS key_count,
			COUNT(*) FILTER (WHERE kc.translated_cnt < lt.cnt)::int AS missing_keys
		FROM key_counts kc
		CROSS JOIN locale_total lt
		GROUP BY kc.namespace
		ORDER BY kc.namespace ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	defer rows.Close()

	out := make([]domain.NamespaceSummary, 0)
	for rows.Next() {
		var ns domain.NamespaceSummary
		if err := rows.Scan(&ns.Namespace, &ns.KeyCount, &ns.MissingKeys); err != nil {
			return nil, err
		}
		out = append(out, ns)
	}
	return out, rows.Err()
}

func (r *TranslationRepo) GetTranslation(ctx context.Context, db DBTX, projectID, keyID uuid.UUID, localeCode string) (*domain.TranslationValue, error) {
	var tv domain.TranslationValue
	err := db.QueryRow(ctx, `
		SELECT id, project_id, translation_key_id, locale_code, value, version, updated_by, updated_at
		FROM translations
		WHERE project_id = $1 AND translation_key_id = $2 AND locale_code = $3
	`, projectID, keyID, localeCode).Scan(
		&tv.ID, &tv.ProjectID, &tv.TranslationKeyID, &tv.LocaleCode,
		&tv.Value, &tv.Version, &tv.UpdatedBy, &tv.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get translation: %w", err)
	}
	return &tv, nil
}

// UpsertTranslationOptimistic enforces optimistic concurrency control using expectedVersion.
// expectedVersion == 0 means the caller expects no existing row (INSERT); > 0 requires exact version match (UPDATE).
func (r *TranslationRepo) UpsertTranslationOptimistic(
	ctx context.Context,
	db DBTX,
	projectID, keyID uuid.UUID,
	localeCode string,
	value json.RawMessage,
	expectedVersion int,
	updatedBy *uuid.UUID,
) (*domain.TranslationValue, error) {
	var tv domain.TranslationValue
	if expectedVersion == 0 {
		err := db.QueryRow(ctx, `
			INSERT INTO translations (project_id, translation_key_id, locale_code, value, version, updated_by)
			VALUES ($1, $2, $3, $4::jsonb, 1, $5)
			RETURNING id, project_id, translation_key_id, locale_code, value, version, updated_by, updated_at
		`, projectID, keyID, localeCode, string(value), updatedBy).Scan(
			&tv.ID, &tv.ProjectID, &tv.TranslationKeyID, &tv.LocaleCode,
			&tv.Value, &tv.Version, &tv.UpdatedBy, &tv.UpdatedAt,
		)
		if err != nil {
			if IsUniqueViolation(err) {
				current, _ := r.GetTranslation(ctx, db, projectID, keyID, localeCode)
				return nil, domain.NewConflictError("version_conflict", "translation was created concurrently by another user", current)
			}
			if IsForeignKeyViolation(err) {
				return nil, domain.ErrNotFound
			}
			return nil, fmt.Errorf("insert translation: %w", err)
		}
		return &tv, nil
	}

	err := db.QueryRow(ctx, `
		UPDATE translations
		SET value = $4::jsonb, version = version + 1, updated_by = $5, updated_at = now()
		WHERE project_id = $1 AND translation_key_id = $2 AND locale_code = $3 AND version = $6
		RETURNING id, project_id, translation_key_id, locale_code, value, version, updated_by, updated_at
	`, projectID, keyID, localeCode, string(value), updatedBy, expectedVersion).Scan(
		&tv.ID, &tv.ProjectID, &tv.TranslationKeyID, &tv.LocaleCode,
		&tv.Value, &tv.Version, &tv.UpdatedBy, &tv.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			current, getErr := r.GetTranslation(ctx, db, projectID, keyID, localeCode)
			if getErr == nil {
				return nil, domain.NewConflictError("version_conflict", "translation was modified concurrently by another user", current)
			}
			return nil, domain.NewConflictError("version_conflict", "translation was deleted concurrently by another user", nil)
		}
		return nil, fmt.Errorf("update translation: %w", err)
	}
	return &tv, nil
}

// UpsertTranslationForce creates or overwrites a translation inside controlled transactions (import / restore).
func (r *TranslationRepo) UpsertTranslationForce(
	ctx context.Context,
	db DBTX,
	projectID, keyID uuid.UUID,
	localeCode string,
	value json.RawMessage,
	updatedBy *uuid.UUID,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO translations (project_id, translation_key_id, locale_code, value, version, updated_by)
		VALUES ($1, $2, $3, $4::jsonb, 1, $5)
		ON CONFLICT (translation_key_id, locale_code) DO UPDATE
		SET value = EXCLUDED.value, version = translations.version + 1, updated_by = EXCLUDED.updated_by, updated_at = now()
	`, projectID, keyID, localeCode, string(value), updatedBy)
	if err != nil {
		return fmt.Errorf("upsert translation force: %w", err)
	}
	return nil
}

func (r *TranslationRepo) DeleteTranslationOptimistic(ctx context.Context, db DBTX, projectID, keyID uuid.UUID, localeCode string, expectedVersion int) error {
	var sqlStr string
	var args []any
	if expectedVersion > 0 {
		sqlStr = `DELETE FROM translations WHERE project_id = $1 AND translation_key_id = $2 AND locale_code = $3 AND version = $4`
		args = []any{projectID, keyID, localeCode, expectedVersion}
	} else {
		sqlStr = `DELETE FROM translations WHERE project_id = $1 AND translation_key_id = $2 AND locale_code = $3`
		args = []any{projectID, keyID, localeCode}
	}
	tag, err := db.Exec(ctx, sqlStr, args...)
	if err != nil {
		return fmt.Errorf("delete translation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		if expectedVersion > 0 {
			if current, getErr := r.GetTranslation(ctx, db, projectID, keyID, localeCode); getErr == nil {
				return domain.NewConflictError("version_conflict", "translation was modified concurrently by another user", current)
			}
		}
		return domain.ErrNotFound
	}
	return nil
}

func (r *TranslationRepo) DeleteLocaleTranslationsByKeyIDs(ctx context.Context, db DBTX, projectID uuid.UUID, localeCode string, keyIDs []uuid.UUID) (int64, error) {
	if len(keyIDs) == 0 {
		return 0, nil
	}
	tag, err := db.Exec(ctx, `
		DELETE FROM translations
		WHERE project_id = $1 AND locale_code = $2 AND translation_key_id = ANY($3)
	`, projectID, localeCode, keyIDs)
	if err != nil {
		return 0, fmt.Errorf("delete locale translations: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *TranslationRepo) LoadLocaleFlatMap(ctx context.Context, db DBTX, projectID uuid.UUID, localeCode string) (map[string]json.RawMessage, error) {
	rows, err := db.Query(ctx, `
		SELECT tk.key, t.value
		FROM translations t
		JOIN translation_keys tk ON tk.id = t.translation_key_id
		WHERE t.project_id = $1 AND t.locale_code = $2
	`, projectID, localeCode)
	if err != nil {
		return nil, fmt.Errorf("load locale flat map: %w", err)
	}
	defer rows.Close()

	out := make(map[string]json.RawMessage)
	for rows.Next() {
		var k string
		var val json.RawMessage
		if err := rows.Scan(&k, &val); err != nil {
			return nil, err
		}
		out[k] = val
	}
	return out, rows.Err()
}

func (r *TranslationRepo) LoadAllDraftFlatMaps(ctx context.Context, db DBTX, projectID uuid.UUID, locales []string) (map[string]map[string]json.RawMessage, error) {
	out := make(map[string]map[string]json.RawMessage, len(locales))
	for _, l := range locales {
		out[l] = make(map[string]json.RawMessage)
	}

	rows, err := db.Query(ctx, `
		SELECT t.locale_code, tk.key, t.value
		FROM translations t
		JOIN translation_keys tk ON tk.id = t.translation_key_id
		WHERE t.project_id = $1
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("load all draft maps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var locale, key string
		var val json.RawMessage
		if err := rows.Scan(&locale, &key, &val); err != nil {
			return nil, err
		}
		if _, ok := out[locale]; !ok {
			out[locale] = make(map[string]json.RawMessage)
		}
		out[locale][key] = val
	}
	return out, rows.Err()
}
