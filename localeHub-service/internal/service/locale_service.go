package service

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type LocaleService struct {
	pool     *pgxpool.Pool
	projects *ProjectService
	projRepo *repository.ProjectRepo
	locales  *repository.LocaleRepo
	audits   *repository.AuditRepo
}

func NewLocaleService(
	pool *pgxpool.Pool,
	projects *ProjectService,
	projRepo *repository.ProjectRepo,
	locales *repository.LocaleRepo,
	audits *repository.AuditRepo,
) *LocaleService {
	return &LocaleService{
		pool:     pool,
		projects: projects,
		projRepo: projRepo,
		locales:  locales,
		audits:   audits,
	}
}

func (s *LocaleService) List(ctx context.Context, actor domain.Actor, slug string) ([]domain.LocaleWithStats, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	return s.locales.ListWithStats(ctx, s.pool, project.ID)
}

func (s *LocaleService) Add(ctx context.Context, actor domain.Actor, slug, code, displayName, bcp47Tag string, isDefault bool) (*domain.ProjectLocale, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	normCode, err := domain.NormalizeLocaleCode(code)
	if err != nil {
		return nil, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = normCode
	}
	bcp47Tag = strings.TrimSpace(bcp47Tag)
	if bcp47Tag != "" {
		bcp47Tag, err = domain.NormalizeLocaleCode(bcp47Tag)
		if err != nil {
			return nil, err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err := s.locales.Create(ctx, tx, project.ID, normCode, displayName, bcp47Tag, false)
	if err != nil {
		return nil, err
	}
	if isDefault {
		if err := s.locales.SetDefault(ctx, tx, project.ID, normCode); err != nil {
			return nil, err
		}
		if err := s.projRepo.UpdateDefaultLocale(ctx, tx, project.ID, normCode); err != nil {
			return nil, err
		}
		created.IsDefault = true
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "locale.created", "project_locale", normCode, map[string]any{
		"displayName": displayName, "bcp47Tag": bcp47Tag, "isDefault": created.IsDefault,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *LocaleService) Update(ctx context.Context, actor domain.Actor, slug, code, displayName, bcp47Tag string, setDefault *bool) (*domain.ProjectLocale, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleEditor)
	if err != nil {
		return nil, err
	}
	existing, err := s.locales.GetByCode(ctx, s.pool, project.ID, code)
	if err != nil {
		return nil, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = existing.DisplayName
	}
	bcp47Tag = strings.TrimSpace(bcp47Tag)
	if bcp47Tag != "" {
		bcp47Tag, err = domain.NormalizeLocaleCode(bcp47Tag)
		if err != nil {
			return nil, err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	updated, err := s.locales.Update(ctx, tx, project.ID, code, displayName, bcp47Tag)
	if err != nil {
		return nil, err
	}
	if setDefault != nil && *setDefault && !updated.IsDefault {
		if err := s.locales.SetDefault(ctx, tx, project.ID, code); err != nil {
			return nil, err
		}
		if err := s.projRepo.UpdateDefaultLocale(ctx, tx, project.ID, code); err != nil {
			return nil, err
		}
		updated.IsDefault = true
	}

	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "locale.updated", "project_locale", code, map[string]any{
		"displayName": updated.DisplayName, "isDefault": updated.IsDefault,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *LocaleService) Delete(ctx context.Context, actor domain.Actor, slug, code string) error {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return err
	}
	existing, err := s.locales.GetByCode(ctx, s.pool, project.ID, code)
	if err != nil {
		return err
	}
	if existing.IsDefault {
		return domain.NewValidationError("cannot remove the project's default language; designate another default first", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.locales.Delete(ctx, tx, project.ID, code); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "locale.deleted", "project_locale", code, nil, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
