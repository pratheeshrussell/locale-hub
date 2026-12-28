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

type ReleaseRepo struct{}

func NewReleaseRepo() *ReleaseRepo { return &ReleaseRepo{} }

func (r *ReleaseRepo) Create(ctx context.Context, db DBTX, rel *domain.Release) (*domain.Release, error) {
	var out domain.Release
	err := db.QueryRow(ctx, `
		INSERT INTO releases (
			project_id, version, description, changelog, published_by, published_by_name,
			restored_from_version, locales, total_keys_count, changed_keys_count,
			added_keys_count, modified_keys_count, removed_keys_count, metadata_hash, published_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING id, project_id, version, description, changelog, published_by, published_by_name,
			restored_from_version, locales, total_keys_count, changed_keys_count,
			added_keys_count, modified_keys_count, removed_keys_count, metadata_hash, created_at, published_at
	`,
		rel.ProjectID, rel.Version, rel.Description, rel.Changelog, rel.PublishedBy, rel.PublishedByName,
		rel.RestoredFromVersion, rel.Locales, rel.TotalKeysCount, rel.ChangedKeysCount,
		rel.AddedKeysCount, rel.ModifiedKeysCount, rel.RemovedKeysCount, rel.MetadataHash, rel.PublishedAt,
	).Scan(
		&out.ID, &out.ProjectID, &out.Version, &out.Description, &out.Changelog, &out.PublishedBy, &out.PublishedByName,
		&out.RestoredFromVersion, &out.Locales, &out.TotalKeysCount, &out.ChangedKeysCount,
		&out.AddedKeysCount, &out.ModifiedKeysCount, &out.RemovedKeysCount, &out.MetadataHash, &out.CreatedAt, &out.PublishedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create release: %w", err)
	}
	return &out, nil
}

func (r *ReleaseRepo) CreateTranslation(ctx context.Context, db DBTX, rt *domain.ReleaseTranslation) error {
	_, err := db.Exec(ctx, `
		INSERT INTO release_translations (release_id, locale_code, json_content, content_hash, content_size, key_count)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, rt.ReleaseID, rt.LocaleCode, rt.JSONContent, rt.ContentHash, rt.ContentSize, rt.KeyCount)
	if err != nil {
		return fmt.Errorf("create release translation (%s): %w", rt.LocaleCode, err)
	}
	return nil
}

func (r *ReleaseRepo) ListByProject(ctx context.Context, db DBTX, projectID uuid.UUID, limit, offset int) ([]domain.Release, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM releases WHERE project_id = $1`, projectID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count releases: %w", err)
	}

	rows, err := db.Query(ctx, `
		SELECT id, project_id, version, description, changelog, published_by, published_by_name,
			restored_from_version, locales, total_keys_count, changed_keys_count,
			added_keys_count, modified_keys_count, removed_keys_count, metadata_hash, created_at, published_at
		FROM releases
		WHERE project_id = $1
		ORDER BY version DESC
		LIMIT $2 OFFSET $3
	`, projectID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list releases: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Release, 0)
	for rows.Next() {
		var rel domain.Release
		if err := rows.Scan(
			&rel.ID, &rel.ProjectID, &rel.Version, &rel.Description, &rel.Changelog, &rel.PublishedBy, &rel.PublishedByName,
			&rel.RestoredFromVersion, &rel.Locales, &rel.TotalKeysCount, &rel.ChangedKeysCount,
			&rel.AddedKeysCount, &rel.ModifiedKeysCount, &rel.RemovedKeysCount, &rel.MetadataHash, &rel.CreatedAt, &rel.PublishedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, rel)
	}
	return out, total, rows.Err()
}

func (r *ReleaseRepo) GetByVersion(ctx context.Context, db DBTX, projectID uuid.UUID, version int) (*domain.Release, error) {
	var rel domain.Release
	err := db.QueryRow(ctx, `
		SELECT id, project_id, version, description, changelog, published_by, published_by_name,
			restored_from_version, locales, total_keys_count, changed_keys_count,
			added_keys_count, modified_keys_count, removed_keys_count, metadata_hash, created_at, published_at
		FROM releases
		WHERE project_id = $1 AND version = $2
	`, projectID, version).Scan(
		&rel.ID, &rel.ProjectID, &rel.Version, &rel.Description, &rel.Changelog, &rel.PublishedBy, &rel.PublishedByName,
		&rel.RestoredFromVersion, &rel.Locales, &rel.TotalKeysCount, &rel.ChangedKeysCount,
		&rel.AddedKeysCount, &rel.ModifiedKeysCount, &rel.RemovedKeysCount, &rel.MetadataHash, &rel.CreatedAt, &rel.PublishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get release v%d: %w", version, err)
	}
	return &rel, nil
}

func (r *ReleaseRepo) ListTranslations(ctx context.Context, db DBTX, releaseID uuid.UUID) ([]domain.ReleaseTranslation, error) {
	rows, err := db.Query(ctx, `
		SELECT id, release_id, locale_code, json_content, content_hash, content_size, key_count, created_at
		FROM release_translations
		WHERE release_id = $1
		ORDER BY locale_code ASC
	`, releaseID)
	if err != nil {
		return nil, fmt.Errorf("list release translations: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ReleaseTranslation, 0)
	for rows.Next() {
		var rt domain.ReleaseTranslation
		if err := rows.Scan(&rt.ID, &rt.ReleaseID, &rt.LocaleCode, &rt.JSONContent, &rt.ContentHash, &rt.ContentSize, &rt.KeyCount, &rt.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (r *ReleaseRepo) GetTranslation(ctx context.Context, db DBTX, releaseID uuid.UUID, localeCode string) (*domain.ReleaseTranslation, error) {
	var rt domain.ReleaseTranslation
	err := db.QueryRow(ctx, `
		SELECT id, release_id, locale_code, json_content, content_hash, content_size, key_count, created_at
		FROM release_translations
		WHERE release_id = $1 AND locale_code = $2
	`, releaseID, localeCode).Scan(
		&rt.ID, &rt.ReleaseID, &rt.LocaleCode, &rt.JSONContent, &rt.ContentHash, &rt.ContentSize, &rt.KeyCount, &rt.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get release translation: %w", err)
	}
	return &rt, nil
}

func (r *ReleaseRepo) GetSnapshotContentMap(ctx context.Context, db DBTX, projectID uuid.UUID, version int) (map[string]string, error) {
	rows, err := db.Query(ctx, `
		SELECT rt.locale_code, rt.json_content
		FROM release_translations rt
		JOIN releases r ON r.id = rt.release_id
		WHERE r.project_id = $1 AND r.version = $2
	`, projectID, version)
	if err != nil {
		return nil, fmt.Errorf("load snapshot map v%d: %w", version, err)
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var locale, content string
		if err := rows.Scan(&locale, &content); err != nil {
			return nil, err
		}
		out[locale] = content
	}
	return out, rows.Err()
}

// DeliveryPayload is the read-optimized snapshot fetched for public/key-protected delivery endpoints.
// Queries strictly touch releases and release_translations (never draft tables).
type DeliveryPayload struct {
	ProjectID        uuid.UUID
	ProjectSlug      string
	IsPublicDelivery bool
	Version          int
	LocaleCode       string
	JSONContent      string
	ContentHash      string
	PublishedAt      time.Time
}

type DeliveryMetadataPayload struct {
	ProjectID        uuid.UUID
	IsPublicDelivery bool
	Metadata         domain.ReleaseMetadata
	MetadataHash     string
}

func (r *ReleaseRepo) GetDeliveryLatestMetadata(ctx context.Context, db DBTX, slug string) (*DeliveryMetadataPayload, error) {
	var p DeliveryMetadataPayload
	err := db.QueryRow(ctx, `
		SELECT p.id, p.slug, p.default_locale, p.is_public_delivery, r.version, r.locales, r.published_at, r.metadata_hash
		FROM projects p
		JOIN releases r ON r.project_id = p.id AND r.version = p.latest_release_version
		WHERE p.slug = $1 AND p.latest_release_version > 0
	`, slug).Scan(
		&p.ProjectID, &p.Metadata.Project, &p.Metadata.DefaultLocale, &p.IsPublicDelivery,
		&p.Metadata.Version, &p.Metadata.Locales, &p.Metadata.PublishedAt, &p.MetadataHash,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("delivery latest metadata: %w", err)
	}
	return &p, nil
}

func (r *ReleaseRepo) GetDeliveryLatestTranslation(ctx context.Context, db DBTX, slug, localeCode string) (*DeliveryPayload, error) {
	var dp DeliveryPayload
	err := db.QueryRow(ctx, `
		SELECT p.id, p.slug, p.is_public_delivery, r.version, rt.locale_code, rt.json_content, rt.content_hash, r.published_at
		FROM projects p
		JOIN releases r ON r.project_id = p.id AND r.version = p.latest_release_version
		JOIN release_translations rt ON rt.release_id = r.id AND rt.locale_code = $2
		WHERE p.slug = $1 AND p.latest_release_version > 0
	`, slug, localeCode).Scan(
		&dp.ProjectID, &dp.ProjectSlug, &dp.IsPublicDelivery, &dp.Version,
		&dp.LocaleCode, &dp.JSONContent, &dp.ContentHash, &dp.PublishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("delivery latest translation: %w", err)
	}
	return &dp, nil
}

func (r *ReleaseRepo) GetDeliveryVersionTranslation(ctx context.Context, db DBTX, slug string, version int, localeCode string) (*DeliveryPayload, error) {
	var dp DeliveryPayload
	err := db.QueryRow(ctx, `
		SELECT p.id, p.slug, p.is_public_delivery, r.version, rt.locale_code, rt.json_content, rt.content_hash, r.published_at
		FROM projects p
		JOIN releases r ON r.project_id = p.id AND r.version = $2
		JOIN release_translations rt ON rt.release_id = r.id AND rt.locale_code = $3
		WHERE p.slug = $1
	`, slug, version, localeCode).Scan(
		&dp.ProjectID, &dp.ProjectSlug, &dp.IsPublicDelivery, &dp.Version,
		&dp.LocaleCode, &dp.JSONContent, &dp.ContentHash, &dp.PublishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("delivery version translation: %w", err)
	}
	return &dp, nil
}
