package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"locale-hub/internal/domain"
)

type ProjectRepo struct{}

func NewProjectRepo() *ProjectRepo { return &ProjectRepo{} }

func (r *ProjectRepo) Create(ctx context.Context, db DBTX, name, slug, description, defaultLocale string, isPublicDelivery bool) (*domain.Project, error) {
	var p domain.Project
	err := db.QueryRow(ctx, `
		INSERT INTO projects (name, slug, description, default_locale, is_public_delivery)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, slug, description, default_locale, is_public_delivery, latest_release_version, created_at, updated_at
	`, name, slug, description, defaultLocale, isPublicDelivery).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultLocale, &p.IsPublicDelivery, &p.LatestReleaseVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, domain.NewConflictError("slug_exists", "a project with this slug already exists", nil)
		}
		return nil, fmt.Errorf("create project: %w", err)
	}
	return &p, nil
}

func (r *ProjectRepo) GetBySlug(ctx context.Context, db DBTX, slug string) (*domain.Project, error) {
	var p domain.Project
	err := db.QueryRow(ctx, `
		SELECT id, name, slug, description, default_locale, is_public_delivery, latest_release_version, created_at, updated_at
		FROM projects WHERE slug = $1
	`, slug).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultLocale, &p.IsPublicDelivery, &p.LatestReleaseVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get project by slug: %w", err)
	}
	return &p, nil
}

func (r *ProjectRepo) GetByIDForUpdate(ctx context.Context, db DBTX, id uuid.UUID) (*domain.Project, error) {
	var p domain.Project
	err := db.QueryRow(ctx, `
		SELECT id, name, slug, description, default_locale, is_public_delivery, latest_release_version, created_at, updated_at
		FROM projects WHERE id = $1 FOR UPDATE
	`, id).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultLocale, &p.IsPublicDelivery, &p.LatestReleaseVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock project: %w", err)
	}
	return &p, nil
}

func (r *ProjectRepo) ListSummaries(ctx context.Context, db DBTX, userID uuid.UUID, isSuperAdmin bool) ([]domain.ProjectSummary, error) {
	var rows pgx.Rows
	var err error

	baseSQL := `
		SELECT
			p.id, p.name, p.slug, p.description, p.default_locale, p.is_public_delivery,
			p.latest_release_version, p.created_at, p.updated_at,
			COALESCE(pm.role, CASE WHEN $2 THEN 'owner' ELSE '' END) AS role,
			(SELECT COUNT(*) FROM project_locales pl WHERE pl.project_id = p.id) AS locale_count,
			(SELECT COUNT(*) FROM translation_keys tk WHERE tk.project_id = p.id) AS key_count,
			GREATEST(
				(SELECT COUNT(*) FROM project_locales pl WHERE pl.project_id = p.id) *
				(SELECT COUNT(*) FROM translation_keys tk WHERE tk.project_id = p.id) -
				(SELECT COUNT(*) FROM translations t WHERE t.project_id = p.id),
				0
			) AS missing_count
		FROM projects p
		LEFT JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = $1
		WHERE ($2 = true OR pm.user_id IS NOT NULL)
		ORDER BY p.updated_at DESC, p.name ASC
	`
	rows, err = db.Query(ctx, baseSQL, userID, isSuperAdmin)
	if err != nil {
		return nil, fmt.Errorf("list project summaries: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProjectSummary, 0)
	for rows.Next() {
		var s domain.ProjectSummary
		if err := rows.Scan(
			&s.ID, &s.Name, &s.Slug, &s.Description, &s.DefaultLocale, &s.IsPublicDelivery,
			&s.LatestReleaseVersion, &s.CreatedAt, &s.UpdatedAt,
			&s.Role, &s.LocaleCount, &s.KeyCount, &s.MissingTranslationCount,
		); err != nil {
			return nil, fmt.Errorf("scan project summary: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) GetSummaryBySlug(ctx context.Context, db DBTX, slug string, userID uuid.UUID, isSuperAdmin bool) (*domain.ProjectSummary, error) {
	var s domain.ProjectSummary
	err := db.QueryRow(ctx, `
		SELECT
			p.id, p.name, p.slug, p.description, p.default_locale, p.is_public_delivery,
			p.latest_release_version, p.created_at, p.updated_at,
			COALESCE(pm.role, CASE WHEN $3 THEN 'owner' ELSE '' END) AS role,
			(SELECT COUNT(*) FROM project_locales pl WHERE pl.project_id = p.id) AS locale_count,
			(SELECT COUNT(*) FROM translation_keys tk WHERE tk.project_id = p.id) AS key_count,
			GREATEST(
				(SELECT COUNT(*) FROM project_locales pl WHERE pl.project_id = p.id) *
				(SELECT COUNT(*) FROM translation_keys tk WHERE tk.project_id = p.id) -
				(SELECT COUNT(*) FROM translations t WHERE t.project_id = p.id),
				0
			) AS missing_count
		FROM projects p
		LEFT JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.slug = $1
	`, slug, userID, isSuperAdmin).Scan(
		&s.ID, &s.Name, &s.Slug, &s.Description, &s.DefaultLocale, &s.IsPublicDelivery,
		&s.LatestReleaseVersion, &s.CreatedAt, &s.UpdatedAt,
		&s.Role, &s.LocaleCount, &s.KeyCount, &s.MissingTranslationCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get project summary: %w", err)
	}
	return &s, nil
}

func (r *ProjectRepo) Update(ctx context.Context, db DBTX, id uuid.UUID, name, description string, isPublicDelivery bool) (*domain.Project, error) {
	var p domain.Project
	err := db.QueryRow(ctx, `
		UPDATE projects
		SET name = $2, description = $3, is_public_delivery = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, name, slug, description, default_locale, is_public_delivery, latest_release_version, created_at, updated_at
	`, id, name, description, isPublicDelivery).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultLocale, &p.IsPublicDelivery, &p.LatestReleaseVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update project: %w", err)
	}
	return &p, nil
}

func (r *ProjectRepo) UpdateDefaultLocale(ctx context.Context, db DBTX, id uuid.UUID, defaultLocale string) error {
	_, err := db.Exec(ctx, `UPDATE projects SET default_locale = $2, updated_at = now() WHERE id = $1`, id, defaultLocale)
	return err
}

func (r *ProjectRepo) UpdateLatestReleaseVersion(ctx context.Context, db DBTX, id uuid.UUID, version int) error {
	_, err := db.Exec(ctx, `UPDATE projects SET latest_release_version = $2, updated_at = now() WHERE id = $1`, id, version)
	return err
}

func (r *ProjectRepo) Delete(ctx context.Context, db DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Members

func (r *ProjectRepo) GetMemberRole(ctx context.Context, db DBTX, projectID, userID uuid.UUID) (string, error) {
	var role string
	err := db.QueryRow(ctx, `SELECT role FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, userID).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("get member role: %w", err)
	}
	return role, nil
}

func (r *ProjectRepo) ListMembers(ctx context.Context, db DBTX, projectID uuid.UUID) ([]domain.ProjectMember, error) {
	rows, err := db.Query(ctx, `
		SELECT pm.id, pm.project_id, pm.user_id, u.email, u.name, pm.role, pm.created_at, pm.updated_at
		FROM project_members pm
		JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = $1
		ORDER BY CASE pm.role WHEN 'owner' THEN 1 WHEN 'editor' THEN 2 ELSE 3 END, u.email ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project members: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProjectMember, 0)
	for rows.Next() {
		var m domain.ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Email, &m.Name, &m.Role, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) UpsertMember(ctx context.Context, db DBTX, projectID, userID uuid.UUID, role string) (*domain.ProjectMember, error) {
	var m domain.ProjectMember
	err := db.QueryRow(ctx, `
		INSERT INTO project_members (project_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (project_id, user_id) DO UPDATE SET role = EXCLUDED.role, updated_at = now()
		RETURNING id, project_id, user_id, role, created_at, updated_at
	`, projectID, userID, role).Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Role, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("upsert project member: %w", err)
	}
	if err := db.QueryRow(ctx, `SELECT email, name FROM users WHERE id = $1`, userID).Scan(&m.Email, &m.Name); err != nil {
		return nil, fmt.Errorf("fetch member user: %w", err)
	}
	return &m, nil
}

func (r *ProjectRepo) CountOwners(ctx context.Context, db DBTX, projectID uuid.UUID) (int, error) {
	var count int
	err := db.QueryRow(ctx, `SELECT COUNT(*) FROM project_members WHERE project_id = $1 AND role = 'owner'`, projectID).Scan(&count)
	return count, err
}

func (r *ProjectRepo) RemoveMember(ctx context.Context, db DBTX, projectID, userID uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, userID)
	if err != nil {
		return fmt.Errorf("remove project member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
