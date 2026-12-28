package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
)

type ReleaseService struct {
	pool         *pgxpool.Pool
	projects     *ProjectService
	projRepo     *repository.ProjectRepo
	locales      *repository.LocaleRepo
	translations *repository.TranslationRepo
	releases     *repository.ReleaseRepo
	audits       *repository.AuditRepo
	maxJSONDepth int

	// Optional hook used in tests to inject failures mid-publish transaction and verify atomicity.
	BeforeCommitHook func(ctx context.Context, tx pgx.Tx) error
}

func NewReleaseService(
	pool *pgxpool.Pool,
	projects *ProjectService,
	projRepo *repository.ProjectRepo,
	locales *repository.LocaleRepo,
	translations *repository.TranslationRepo,
	releases *repository.ReleaseRepo,
	audits *repository.AuditRepo,
	maxJSONDepth int,
) *ReleaseService {
	return &ReleaseService{
		pool:         pool,
		projects:     projects,
		projRepo:     projRepo,
		locales:      locales,
		translations: translations,
		releases:     releases,
		audits:       audits,
		maxJSONDepth: maxJSONDepth,
	}
}

func (s *ReleaseService) List(ctx context.Context, actor domain.Actor, slug string, page, limit int) ([]domain.Release, int, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	return s.releases.ListByProject(ctx, s.pool, project.ID, limit, (page-1)*limit)
}

func (s *ReleaseService) GetDetail(ctx context.Context, actor domain.Actor, slug string, version int) (*domain.ReleaseDetail, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	rel, err := s.releases.GetByVersion(ctx, s.pool, project.ID, version)
	if err != nil {
		return nil, err
	}
	snaps, err := s.releases.ListTranslations(ctx, s.pool, rel.ID)
	if err != nil {
		return nil, err
	}
	summaries := make([]domain.ReleaseLocaleSummary, 0, len(snaps))
	for _, rt := range snaps {
		summaries = append(summaries, domain.ReleaseLocaleSummary{
			LocaleCode:  rt.LocaleCode,
			ContentHash: rt.ContentHash,
			ContentSize: rt.ContentSize,
			KeyCount:    rt.KeyCount,
		})
	}
	return &domain.ReleaseDetail{
		Release:   *rel,
		Snapshots: summaries,
	}, nil
}

func (s *ReleaseService) GetLocaleSnapshot(ctx context.Context, actor domain.Actor, slug string, version int, localeCode string) (*domain.ReleaseTranslation, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	rel, err := s.releases.GetByVersion(ctx, s.pool, project.ID, version)
	if err != nil {
		return nil, err
	}
	return s.releases.GetTranslation(ctx, s.pool, rel.ID, localeCode)
}

func (s *ReleaseService) PreviewPublish(ctx context.Context, actor domain.Actor, slug string) (*domain.PublishPreview, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}

	localeStats, err := s.locales.ListWithStats(ctx, s.pool, project.ID)
	if err != nil {
		return nil, err
	}
	localeCodes := make([]string, 0, len(localeStats))
	totalKeys := 0
	for i, l := range localeStats {
		localeCodes = append(localeCodes, l.Code)
		if i == 0 {
			totalKeys = l.TotalKeys
		}
	}

	draftMaps, err := s.translations.LoadAllDraftFlatMaps(ctx, s.pool, project.ID, localeCodes)
	if err != nil {
		return nil, err
	}

	prevMaps := make(map[string]map[string]json.RawMessage)
	if project.LatestReleaseVersion > 0 {
		rawSnaps, err := s.releases.GetSnapshotContentMap(ctx, s.pool, project.ID, project.LatestReleaseVersion)
		if err != nil {
			return nil, err
		}
		prevMaps, err = domain.ParseSnapshotMap(rawSnaps, s.maxJSONDepth)
		if err != nil {
			return nil, err
		}
	}

	nextVersion := project.LatestReleaseVersion + 1
	diff := domain.DiffReleaseMaps(project.LatestReleaseVersion, nextVersion, prevMaps, draftMaps, "")

	// Also consider locale list additions/removals as changes even if empty.
	hasChanges := project.LatestReleaseVersion == 0 || diff.ChangedKeysCount > 0 || len(prevMaps) != len(draftMaps)
	if !hasChanges {
		for lc := range draftMaps {
			if _, ok := prevMaps[lc]; !ok {
				hasChanges = true
				break
			}
		}
	}

	return &domain.PublishPreview{
		CurrentLatestVersion: project.LatestReleaseVersion,
		NextVersion:          nextVersion,
		TotalKeys:            totalKeys,
		HasChanges:           hasChanges,
		Diff:                 diff,
		LocaleCompleteness:   localeStats,
	}, nil
}

// Publish atomically snapshots all supported locales of a project into a new immutable release version.
func (s *ReleaseService) Publish(ctx context.Context, actor domain.Actor, slug, description, changelog string) (*domain.Release, error) {
	authorizedProj, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialize concurrent publications on this project.
	project, err := s.projRepo.GetByIDForUpdate(ctx, tx, authorizedProj.ID)
	if err != nil {
		return nil, err
	}

	localeCodes, err := s.locales.ListCodes(ctx, tx, project.ID)
	if err != nil {
		return nil, err
	}
	if len(localeCodes) == 0 {
		return nil, domain.NewValidationError("project must have at least one language before publishing", nil)
	}

	allKeyNames, err := s.translations.ListAllKeyNames(ctx, tx, project.ID)
	if err != nil {
		return nil, err
	}

	draftMaps, err := s.translations.LoadAllDraftFlatMaps(ctx, tx, project.ID, localeCodes)
	if err != nil {
		return nil, err
	}

	prevMaps := make(map[string]map[string]json.RawMessage)
	if project.LatestReleaseVersion > 0 {
		rawSnaps, err := s.releases.GetSnapshotContentMap(ctx, tx, project.ID, project.LatestReleaseVersion)
		if err != nil {
			return nil, err
		}
		prevMaps, err = domain.ParseSnapshotMap(rawSnaps, s.maxJSONDepth)
		if err != nil {
			return nil, err
		}
	}

	nextVersion := project.LatestReleaseVersion + 1
	diff := domain.DiffReleaseMaps(project.LatestReleaseVersion, nextVersion, prevMaps, draftMaps, "")

	now := time.Now().UTC().Truncate(time.Second)
	metaHash := computeMetadataHash(project.Slug, nextVersion, project.DefaultLocale, localeCodes)

	publisherName := actor.Name
	if publisherName == "" {
		publisherName = actor.Email
	}

	relInput := &domain.Release{
		ProjectID:         project.ID,
		Version:           nextVersion,
		Description:       strings.TrimSpace(description),
		Changelog:         strings.TrimSpace(changelog),
		PublishedBy:       &actor.UserID,
		PublishedByName:   publisherName,
		Locales:           localeCodes,
		TotalKeysCount:    len(allKeyNames),
		ChangedKeysCount:  diff.ChangedKeysCount,
		AddedKeysCount:    diff.TotalAdded,
		ModifiedKeysCount: diff.TotalModified,
		RemovedKeysCount:  diff.TotalRemoved,
		MetadataHash:      metaHash,
		PublishedAt:       now,
	}

	createdRel, err := s.releases.Create(ctx, tx, relInput)
	if err != nil {
		return nil, err
	}

	for _, lc := range localeCodes {
		flat := draftMaps[lc]
		jsonText, hash, err := domain.BuildNestedJSON(flat, false)
		if err != nil {
			return nil, err
		}
		rt := &domain.ReleaseTranslation{
			ReleaseID:   createdRel.ID,
			LocaleCode:  lc,
			JSONContent: jsonText,
			ContentHash: hash,
			ContentSize: len(jsonText),
			KeyCount:    len(flat),
		}
		if err := s.releases.CreateTranslation(ctx, tx, rt); err != nil {
			return nil, err
		}
	}

	if err := s.projRepo.UpdateLatestReleaseVersion(ctx, tx, project.ID, nextVersion); err != nil {
		return nil, err
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "release.published", "release", fmt.Sprintf("v%d", nextVersion), map[string]any{
		"version":          nextVersion,
		"locales":          localeCodes,
		"changedKeysCount": diff.ChangedKeysCount,
	}, actor.IPAddress); err != nil {
		return nil, err
	}

	if s.BeforeCommitHook != nil {
		if err := s.BeforeCommitHook(ctx, tx); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return createdRel, nil
}

func (s *ReleaseService) Compare(ctx context.Context, actor domain.Actor, slug string, fromVersion, toVersion int, filterLocale string) (*domain.ReleaseDiff, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	if fromVersion < 1 || toVersion < 1 {
		return nil, domain.NewValidationError("from and to release versions must be >= 1", nil)
	}
	if _, err := s.releases.GetByVersion(ctx, s.pool, project.ID, fromVersion); err != nil {
		return nil, err
	}
	if _, err := s.releases.GetByVersion(ctx, s.pool, project.ID, toVersion); err != nil {
		return nil, err
	}

	fromRaw, err := s.releases.GetSnapshotContentMap(ctx, s.pool, project.ID, fromVersion)
	if err != nil {
		return nil, err
	}
	toRaw, err := s.releases.GetSnapshotContentMap(ctx, s.pool, project.ID, toVersion)
	if err != nil {
		return nil, err
	}

	fromMaps, err := domain.ParseSnapshotMap(fromRaw, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}
	toMaps, err := domain.ParseSnapshotMap(toRaw, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}

	diff := domain.DiffReleaseMaps(fromVersion, toVersion, fromMaps, toMaps, filterLocale)
	return &diff, nil
}

// Restore creates a brand-new release v(latest+1) copying the immutable snapshots of targetVersion.
// Never modifies historical releases or decreases version numbers.
// If syncDraft is true, drafts are also reconciled atomically to match targetVersion.
func (s *ReleaseService) Restore(ctx context.Context, actor domain.Actor, slug string, targetVersion int, description string, syncDraft bool) (*domain.Release, error) {
	authorizedProj, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	if targetVersion < 1 {
		return nil, domain.NewValidationError("target release version must be >= 1", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	project, err := s.projRepo.GetByIDForUpdate(ctx, tx, authorizedProj.ID)
	if err != nil {
		return nil, err
	}

	sourceRel, err := s.releases.GetByVersion(ctx, tx, project.ID, targetVersion)
	if err != nil {
		return nil, err
	}
	sourceSnaps, err := s.releases.ListTranslations(ctx, tx, sourceRel.ID)
	if err != nil {
		return nil, err
	}

	// Build flat maps to compute diff relative to current latest release.
	sourceRaw := make(map[string]string, len(sourceSnaps))
	for _, sn := range sourceSnaps {
		sourceRaw[sn.LocaleCode] = sn.JSONContent
	}
	sourceMaps, err := domain.ParseSnapshotMap(sourceRaw, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}

	latestRaw, err := s.releases.GetSnapshotContentMap(ctx, tx, project.ID, project.LatestReleaseVersion)
	if err != nil {
		return nil, err
	}
	latestMaps, err := domain.ParseSnapshotMap(latestRaw, s.maxJSONDepth)
	if err != nil {
		return nil, err
	}

	nextVersion := project.LatestReleaseVersion + 1
	diff := domain.DiffReleaseMaps(project.LatestReleaseVersion, nextVersion, latestMaps, sourceMaps, "")

	desc := strings.TrimSpace(description)
	if desc == "" {
		desc = fmt.Sprintf("Restored from v%d", targetVersion)
	}

	now := time.Now().UTC().Truncate(time.Second)
	metaHash := computeMetadataHash(project.Slug, nextVersion, project.DefaultLocale, sourceRel.Locales)

	publisherName := actor.Name
	if publisherName == "" {
		publisherName = actor.Email
	}

	restoredFrom := targetVersion
	relInput := &domain.Release{
		ProjectID:           project.ID,
		Version:             nextVersion,
		Description:         desc,
		Changelog:           fmt.Sprintf("Restored contents of immutable release v%d", targetVersion),
		PublishedBy:         &actor.UserID,
		PublishedByName:     publisherName,
		RestoredFromVersion: &restoredFrom,
		Locales:             sourceRel.Locales,
		TotalKeysCount:      sourceRel.TotalKeysCount,
		ChangedKeysCount:    diff.ChangedKeysCount,
		AddedKeysCount:      diff.TotalAdded,
		ModifiedKeysCount:   diff.TotalModified,
		RemovedKeysCount:    diff.TotalRemoved,
		MetadataHash:        metaHash,
		PublishedAt:         now,
	}

	createdRel, err := s.releases.Create(ctx, tx, relInput)
	if err != nil {
		return nil, err
	}

	for _, sn := range sourceSnaps {
		rt := &domain.ReleaseTranslation{
			ReleaseID:   createdRel.ID,
			LocaleCode:  sn.LocaleCode,
			JSONContent: sn.JSONContent,
			ContentHash: sn.ContentHash,
			ContentSize: sn.ContentSize,
			KeyCount:    sn.KeyCount,
		}
		if err := s.releases.CreateTranslation(ctx, tx, rt); err != nil {
			return nil, err
		}
	}

	if err := s.projRepo.UpdateLatestReleaseVersion(ctx, tx, project.ID, nextVersion); err != nil {
		return nil, err
	}

	if syncDraft {
		if err := s.syncDraftsFromMaps(ctx, tx, project.ID, sourceRel.Locales, sourceMaps, actor.UserID); err != nil {
			return nil, err
		}
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "release.restored", "release", fmt.Sprintf("v%d", nextVersion), map[string]any{
		"version":             nextVersion,
		"restoredFromVersion": targetVersion,
		"syncDraft":           syncDraft,
	}, actor.IPAddress); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return createdRel, nil
}

func (s *ReleaseService) syncDraftsFromMaps(
	ctx context.Context,
	tx pgx.Tx,
	projectID uuid.UUID,
	targetLocales []string,
	sourceMaps map[string]map[string]json.RawMessage,
	actorUserID uuid.UUID,
) error {
	// Ensure every locale present in the restored release exists in project_locales.
	existingLocales, err := s.locales.ListCodes(ctx, tx, projectID)
	if err != nil {
		return err
	}
	existingSet := make(map[string]bool, len(existingLocales))
	for _, lc := range existingLocales {
		existingSet[lc] = true
	}
	for _, lc := range targetLocales {
		if !existingSet[lc] {
			if _, err := s.locales.Create(ctx, tx, projectID, lc, lc, lc, false); err != nil {
				return err
			}
		}
	}

	if err := s.translations.ClearProjectDrafts(ctx, tx, projectID); err != nil {
		return err
	}

	// Collect all distinct keys across all restored locales.
	allKeysSet := make(map[string]struct{})
	for _, flat := range sourceMaps {
		for k := range flat {
			allKeysSet[k] = struct{}{}
		}
	}
	allKeys := make([]string, 0, len(allKeysSet))
	for k := range allKeysSet {
		allKeys = append(allKeys, k)
	}
	sort.Strings(allKeys)

	keyIDs := make(map[string]uuid.UUID, len(allKeys))
	for _, k := range allKeys {
		ns, err := domain.ValidateKeyPath(k, s.maxJSONDepth)
		if err != nil {
			return err
		}
		created, err := s.translations.CreateKey(ctx, tx, projectID, k, ns, "")
		if err != nil {
			return err
		}
		keyIDs[k] = created.ID
	}

	for lc, flat := range sourceMaps {
		for k, val := range flat {
			if err := s.translations.UpsertTranslationForce(ctx, tx, projectID, keyIDs[k], lc, val, &actorUserID); err != nil {
				return err
			}
		}
	}
	return nil
}

func computeMetadataHash(slug string, version int, defaultLocale string, locales []string) string {
	b, _ := json.Marshal(struct {
		Project       string   `json:"project"`
		Version       int      `json:"version"`
		DefaultLocale string   `json:"defaultLocale"`
		Locales       []string `json:"locales"`
	}{
		Project:       slug,
		Version:       version,
		DefaultLocale: defaultLocale,
		Locales:       locales,
	})
	return security.SHA256Hex(string(b))
}
