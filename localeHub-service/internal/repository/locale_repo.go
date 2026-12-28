package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"locale-hub/internal/domain"
)

type LocaleRepo struct{}

func NewLocaleRepo() *LocaleRepo { return &LocaleRepo{} }

func (r *LocaleRepo) Create(ctx context.Context, db DBTX, projectID uuid.UUID, code, displayName, bcp47Tag string, isDefault bool) (*domain.ProjectLocale, error) {
	var l domain.ProjectLocale
	err := db.QueryRow(ctx, `
		INSERT INTO project_locales (project_id, code, display_name, bcp47_tag, is_default)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, project_id, code, display_name, bcp47_tag, is_default, created_at
	`, projectID, code, displayName, bcp47Tag, isDefault).Scan(
		&l.ID, &l.ProjectID, &l.Code, &l.DisplayName, &l.BCP47Tag, &l.IsDefault, &l.CreatedAt,
	)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, domain.NewConflictError("locale_exists", fmt.Sprintf("locale %q already exists in this project", code), nil)
		}
		return nil, fmt.Errorf("create locale: %w", err)
	}
	return &l, nil
}

func (r *LocaleRepo) GetByCode(ctx context.Context, db DBTX, projectID uuid.UUID, code string) (*domain.ProjectLocale, error) {
	var l domain.ProjectLocale
	err := db.QueryRow(ctx, `
		SELECT id, project_id, code, display_name, bcp47_tag, is_default, created_at
		FROM project_locales WHERE project_id = $1 AND code = $2
	`, projectID, code).Scan(
		&l.ID, &l.ProjectID, &l.Code, &l.DisplayName, &l.BCP47Tag, &l.IsDefault, &l.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get locale: %w", err)
	}
	return &l, nil
}

func (r *LocaleRepo) ListWithStats(ctx context.Context, db DBTX, projectID uuid.UUID) ([]domain.LocaleWithStats, error) {
	rows, err := db.Query(ctx, `
		WITH key_total AS (
			SELECT COUNT(*)::int AS total FROM translation_keys WHERE project_id = $1
		)
		SELECT
			pl.id, pl.project_id, pl.code, pl.display_name, pl.bcp47_tag, pl.is_default, pl.created_at,
			kt.total,
			COUNT(t.id)::int AS translated
		FROM project_locales pl
		CROSS JOIN key_total kt
		LEFT JOIN translations t ON t.project_id = pl.project_id AND t.locale_code = pl.code
		WHERE pl.project_id = $1
		GROUP BY pl.id, kt.total
		ORDER BY pl.is_default DESC, pl.code ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list locales with stats: %w", err)
	}
	defer rows.Close()

	out := make([]domain.LocaleWithStats, 0)
	for rows.Next() {
		var l domain.LocaleWithStats
		if err := rows.Scan(
			&l.ID, &l.ProjectID, &l.Code, &l.DisplayName, &l.BCP47Tag, &l.IsDefault, &l.CreatedAt,
			&l.TotalKeys, &l.TranslatedKeys,
		); err != nil {
			return nil, fmt.Errorf("scan locale stats: %w", err)
		}
		l.MissingKeys = l.TotalKeys - l.TranslatedKeys
		if l.MissingKeys < 0 {
			l.MissingKeys = 0
		}
		if l.TotalKeys > 0 {
			l.CompletionRatio = float64(l.TranslatedKeys) / float64(l.TotalKeys)
		} else {
			l.CompletionRatio = 1.0
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *LocaleRepo) ListCodes(ctx context.Context, db DBTX, projectID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT code FROM project_locales WHERE project_id = $1 ORDER BY is_default DESC, code ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list locale codes: %w", err)
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *LocaleRepo) Update(ctx context.Context, db DBTX, projectID uuid.UUID, code, displayName, bcp47Tag string) (*domain.ProjectLocale, error) {
	var l domain.ProjectLocale
	err := db.QueryRow(ctx, `
		UPDATE project_locales
		SET display_name = $3, bcp47_tag = $4
		WHERE project_id = $1 AND code = $2
		RETURNING id, project_id, code, display_name, bcp47_tag, is_default, created_at
	`, projectID, code, displayName, bcp47Tag).Scan(
		&l.ID, &l.ProjectID, &l.Code, &l.DisplayName, &l.BCP47Tag, &l.IsDefault, &l.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update locale: %w", err)
	}
	return &l, nil
}

func (r *LocaleRepo) SetDefault(ctx context.Context, db DBTX, projectID uuid.UUID, code string) error {
	if _, err := db.Exec(ctx, `UPDATE project_locales SET is_default = false WHERE project_id = $1 AND is_default = true`, projectID); err != nil {
		return fmt.Errorf("clear default locale: %w", err)
	}
	tag, err := db.Exec(ctx, `UPDATE project_locales SET is_default = true WHERE project_id = $1 AND code = $2`, projectID, code)
	if err != nil {
		return fmt.Errorf("set default locale: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *LocaleRepo) Delete(ctx context.Context, db DBTX, projectID uuid.UUID, code string) error {
	tag, err := db.Exec(ctx, `DELETE FROM project_locales WHERE project_id = $1 AND code = $2`, projectID, code)
	if err != nil {
		return fmt.Errorf("delete locale: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
