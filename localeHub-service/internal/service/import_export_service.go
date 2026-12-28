package service

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type ImportExportService struct {
	pool           *pgxpool.Pool
	projects       *ProjectService
	locales        *repository.LocaleRepo
	translations   *repository.TranslationRepo
	releases       *repository.ReleaseRepo
	audits         *repository.AuditRepo
	maxImportBytes int
	maxJSONDepth   int
	maxImportKeys  int
}

func NewImportExportService(
	pool *pgxpool.Pool,
	projects *ProjectService,
	locales *repository.LocaleRepo,
	translations *repository.TranslationRepo,
	releases *repository.ReleaseRepo,
	audits *repository.AuditRepo,
	maxImportBytes, maxJSONDepth, maxImportKeys int,
) *ImportExportService {
	return &ImportExportService{
		pool:           pool,
		projects:       projects,
		locales:        locales,
		translations:   translations,
		releases:       releases,
		audits:         audits,
		maxImportBytes: maxImportBytes,
		maxJSONDepth:   maxJSONDepth,
		maxImportKeys:  maxImportKeys,
	}
}

func (s *ImportExportService) PreviewImport(
	ctx context.Context,
	actor domain.Actor,
	slug, localeCode string,
	rawJSON []byte,
	mode domain.ImportMode,
) (*domain.ImportPreview, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	if mode == "" {
		mode = domain.ImportModeMerge
	}
	if mode != domain.ImportModeMerge && mode != domain.ImportModeReplace {
		return nil, domain.NewValidationError("mode must be 'merge' or 'replace'", map[string]string{"mode": "invalid"})
	}
	if _, err := s.locales.GetByCode(ctx, s.pool, project.ID, localeCode); err != nil {
		return nil, err
	}

	uploaded, err := domain.ParseAndFlattenJSON(rawJSON, s.maxImportBytes, s.maxJSONDepth, s.maxImportKeys)
	if err != nil {
		return nil, err
	}

	// Validate path conflicts against existing project keys (excluding keys that would be removed in replace mode if they have no other locale values).
	allKeys, err := s.translations.ListAllKeyNames(ctx, s.pool, project.ID)
	if err != nil {
		return nil, err
	}
	for k := range uploaded {
		if err := domain.CheckKeyPathConflict(allKeys, k); err != nil {
			return nil, err
		}
	}

	currentLocaleMap, err := s.translations.LoadLocaleFlatMap(ctx, s.pool, project.ID, localeCode)
	if err != nil {
		return nil, err
	}

	return buildImportPreview(localeCode, mode, currentLocaleMap, uploaded), nil
}

func (s *ImportExportService) ApplyImport(
	ctx context.Context,
	actor domain.Actor,
	slug, localeCode string,
	rawJSON []byte,
	mode domain.ImportMode,
) (*domain.ImportResult, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	if mode == "" {
		mode = domain.ImportModeMerge
	}
	if mode != domain.ImportModeMerge && mode != domain.ImportModeReplace {
		return nil, domain.NewValidationError("mode must be 'merge' or 'replace'", map[string]string{"mode": "invalid"})
	}

	uploaded, err := domain.ParseAndFlattenJSON(rawJSON, s.maxImportBytes, s.maxJSONDepth, s.maxImportKeys)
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

	existingKeysMap, err := s.translations.ListAllKeysMap(ctx, tx, project.ID)
	if err != nil {
		return nil, err
	}
	currentLocaleMap, err := s.translations.LoadLocaleFlatMap(ctx, tx, project.ID, localeCode)
	if err != nil {
		return nil, err
	}

	// In replace mode, remove translations for keys missing from uploaded JSON first,
	// and prune keys that have no remaining translations in any locale.
	var removedKeyIDs []uuid.UUID
	removedCount := 0
	if mode == domain.ImportModeReplace {
		for k := range currentLocaleMap {
			if _, ok := uploaded[k]; !ok {
				if keyObj, exists := existingKeysMap[k]; exists {
					removedKeyIDs = append(removedKeyIDs, keyObj.ID)
					removedCount++
				}
			}
		}
		if len(removedKeyIDs) > 0 {
			if _, err := s.translations.DeleteLocaleTranslationsByKeyIDs(ctx, tx, project.ID, localeCode, removedKeyIDs); err != nil {
				return nil, err
			}
			if _, err := s.translations.DeleteKeysWithoutTranslations(ctx, tx, project.ID, removedKeyIDs); err != nil {
				return nil, err
			}
			// Reload keys map after pruning so conflict checks reflect remaining keys.
			existingKeysMap, err = s.translations.ListAllKeysMap(ctx, tx, project.ID)
			if err != nil {
				return nil, err
			}
		}
	}

	existingKeyNames := make([]string, 0, len(existingKeysMap))
	for k := range existingKeysMap {
		existingKeyNames = append(existingKeyNames, k)
	}

	uploadedKeys := make([]string, 0, len(uploaded))
	for k := range uploaded {
		uploadedKeys = append(uploadedKeys, k)
	}
	sort.Strings(uploadedKeys)

	addedCount := 0
	modifiedCount := 0
	unchangedCount := 0

	for _, k := range uploadedKeys {
		newVal := uploaded[k]
		keyObj, exists := existingKeysMap[k]
		if !exists {
			ns, err := domain.ValidateKeyPath(k, s.maxJSONDepth)
			if err != nil {
				return nil, err
			}
			if err := domain.CheckKeyPathConflict(existingKeyNames, k); err != nil {
				return nil, err
			}
			created, err := s.translations.CreateKey(ctx, tx, project.ID, k, ns, "")
			if err != nil {
				return nil, err
			}
			keyObj = *created
			existingKeysMap[k] = keyObj
			existingKeyNames = append(existingKeyNames, k)
		}

		if oldVal, hasCurrent := currentLocaleMap[k]; hasCurrent {
			if domain.EqualJSONValues(oldVal, newVal) {
				unchangedCount++
				continue
			}
			modifiedCount++
		} else {
			addedCount++
		}

		if err := s.translations.UpsertTranslationForce(ctx, tx, project.ID, keyObj.ID, localeCode, newVal, &actor.UserID); err != nil {
			return nil, err
		}
	}

	res := &domain.ImportResult{
		Locale:         localeCode,
		Mode:           mode,
		AddedCount:     addedCount,
		ModifiedCount:  modifiedCount,
		RemovedCount:   removedCount,
		UnchangedCount: unchangedCount,
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "import.applied", "project_locale", localeCode, res, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *ImportExportService) ExportLocale(
	ctx context.Context,
	actor domain.Actor,
	slug, localeCode string,
	releaseVersion int,
	format string,
) (string, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return "", err
	}
	if format == "" {
		format = "nested"
	}
	if format != "nested" && format != "flat" {
		return "", domain.NewValidationError("format must be 'nested' or 'flat'", map[string]string{"format": "invalid"})
	}

	var flat map[string]json.RawMessage
	if releaseVersion > 0 {
		rel, err := s.releases.GetByVersion(ctx, s.pool, project.ID, releaseVersion)
		if err != nil {
			return "", err
		}
		rt, err := s.releases.GetTranslation(ctx, s.pool, rel.ID, localeCode)
		if err != nil {
			return "", err
		}
		flat, err = domain.ParseAndFlattenJSON([]byte(rt.JSONContent), 0, s.maxJSONDepth, 0)
		if err != nil {
			return "", err
		}
	} else {
		if _, err := s.locales.GetByCode(ctx, s.pool, project.ID, localeCode); err != nil {
			return "", err
		}
		flat, err = s.translations.LoadLocaleFlatMap(ctx, s.pool, project.ID, localeCode)
		if err != nil {
			return "", err
		}
	}

	if format == "flat" {
		pretty, _, err := domain.BuildFlatJSON(flat, true)
		return pretty, err
	}
	pretty, _, err := domain.BuildNestedJSON(flat, true)
	return pretty, err
}

func buildImportPreview(locale string, mode domain.ImportMode, current, uploaded map[string]json.RawMessage) *domain.ImportPreview {
	preview := &domain.ImportPreview{
		Locale:            locale,
		Mode:              mode,
		TotalUploadedKeys: len(uploaded),
		Added:             make([]domain.ImportDiffItem, 0),
		Modified:          make([]domain.ImportDiffItem, 0),
		Removed:           make([]domain.ImportDiffItem, 0),
	}

	upKeys := make([]string, 0, len(uploaded))
	for k := range uploaded {
		upKeys = append(upKeys, k)
	}
	sort.Strings(upKeys)

	for _, k := range upKeys {
		newVal := uploaded[k]
		if oldVal, ok := current[k]; !ok {
			preview.Added = append(preview.Added, domain.ImportDiffItem{Key: k, NewValue: newVal})
		} else if !domain.EqualJSONValues(oldVal, newVal) {
			preview.Modified = append(preview.Modified, domain.ImportDiffItem{Key: k, OldValue: oldVal, NewValue: newVal})
		} else {
			preview.UnchangedCount++
		}
	}

	curKeys := make([]string, 0, len(current))
	for k := range current {
		curKeys = append(curKeys, k)
	}
	sort.Strings(curKeys)

	for _, k := range curKeys {
		if _, ok := uploaded[k]; !ok {
			preview.MissingInUploadCount++
			if mode == domain.ImportModeReplace {
				preview.Removed = append(preview.Removed, domain.ImportDiffItem{Key: k, OldValue: current[k]})
			}
		}
	}

	return preview
}
