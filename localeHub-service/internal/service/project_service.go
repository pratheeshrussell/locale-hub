package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type ProjectService struct {
	pool     *pgxpool.Pool
	projects *repository.ProjectRepo
	locales  *repository.LocaleRepo
	users    *repository.UserRepo
	audits   *repository.AuditRepo
}

func NewProjectService(
	pool *pgxpool.Pool,
	projects *repository.ProjectRepo,
	locales *repository.LocaleRepo,
	users *repository.UserRepo,
	audits *repository.AuditRepo,
) *ProjectService {
	return &ProjectService{
		pool:     pool,
		projects: projects,
		locales:  locales,
		users:    users,
		audits:   audits,
	}
}

// Authorize resolves a project by slug and verifies the actor has at least minRole.
func (s *ProjectService) Authorize(ctx context.Context, actor domain.Actor, slug, minRole string) (*domain.Project, string, error) {
	project, err := s.projects.GetBySlug(ctx, s.pool, slug)
	if err != nil {
		return nil, "", err
	}
	if actor.GlobalRole == domain.GlobalRoleSuperAdmin {
		return project, domain.ProjectRoleOwner, nil
	}
	role, err := s.projects.GetMemberRole(ctx, s.pool, project.ID, actor.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, "", domain.ErrForbidden
		}
		return nil, "", err
	}
	if domain.RoleRank(role) < domain.RoleRank(minRole) {
		return nil, "", domain.ErrForbidden
	}
	return project, role, nil
}

func (s *ProjectService) List(ctx context.Context, actor domain.Actor) ([]domain.ProjectSummary, error) {
	return s.projects.ListSummaries(ctx, s.pool, actor.UserID, actor.GlobalRole == domain.GlobalRoleSuperAdmin)
}

func (s *ProjectService) GetSummary(ctx context.Context, actor domain.Actor, slug string) (*domain.ProjectSummary, error) {
	if _, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleViewer); err != nil {
		return nil, err
	}
	return s.projects.GetSummaryBySlug(ctx, s.pool, slug, actor.UserID, actor.GlobalRole == domain.GlobalRoleSuperAdmin)
}

func (s *ProjectService) Create(
	ctx context.Context,
	actor domain.Actor,
	name, slug, description, defaultLocale, defaultLocaleName string,
	isPublicDelivery *bool,
) (*domain.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, domain.NewValidationError("project name must be between 1 and 120 characters", map[string]string{"name": "required"})
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if err := domain.ValidateSlug(slug); err != nil {
		return nil, err
	}
	if defaultLocale == "" {
		defaultLocale = "en"
	}
	normLocale, err := domain.NormalizeLocaleCode(defaultLocale)
	if err != nil {
		return nil, err
	}
	defaultLocaleName = strings.TrimSpace(defaultLocaleName)
	if defaultLocaleName == "" {
		defaultLocaleName = normLocale
	}
	publicDelivery := true
	if isPublicDelivery != nil {
		publicDelivery = *isPublicDelivery
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	project, err := s.projects.Create(ctx, tx, name, slug, strings.TrimSpace(description), normLocale, publicDelivery)
	if err != nil {
		return nil, err
	}
	if _, err := s.locales.Create(ctx, tx, project.ID, normLocale, defaultLocaleName, normLocale, true); err != nil {
		return nil, err
	}
	if _, err := s.projects.UpsertMember(ctx, tx, project.ID, actor.UserID, domain.ProjectRoleOwner); err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "project.created", "project", project.ID.String(), map[string]any{
		"slug": project.Slug, "defaultLocale": normLocale, "isPublicDelivery": publicDelivery,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return project, nil
}

func (s *ProjectService) Update(ctx context.Context, actor domain.Actor, slug, name, description string, isPublicDelivery *bool) (*domain.Project, error) {
	project, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = project.Name
	}
	if len(name) > 120 {
		return nil, domain.NewValidationError("project name cannot exceed 120 characters", map[string]string{"name": "too long"})
	}
	publicDelivery := project.IsPublicDelivery
	if isPublicDelivery != nil {
		publicDelivery = *isPublicDelivery
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	updated, err := s.projects.Update(ctx, tx, project.ID, name, strings.TrimSpace(description), publicDelivery)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "project.updated", "project", project.ID.String(), map[string]any{
		"name": updated.Name, "isPublicDelivery": updated.IsPublicDelivery,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *ProjectService) Delete(ctx context.Context, actor domain.Actor, slug string) error {
	project, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.audits.Record(ctx, tx, nil, "user", &actor.UserID, actor.Email, "project.deleted", "project", project.ID.String(), map[string]any{
		"slug": project.Slug, "name": project.Name,
	}, actor.IPAddress); err != nil {
		return err
	}
	if err := s.projects.Delete(ctx, tx, project.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *ProjectService) ListMembers(ctx context.Context, actor domain.Actor, slug string) ([]domain.ProjectMember, error) {
	project, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, err
	}
	return s.projects.ListMembers(ctx, s.pool, project.ID)
}

func (s *ProjectService) AddOrUpdateMember(ctx context.Context, actor domain.Actor, slug, email, role string) (*domain.ProjectMember, error) {
	project, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return nil, err
	}
	if domain.RoleRank(role) == 0 {
		return nil, domain.NewValidationError("invalid project role", map[string]string{"role": "must be owner, editor, or viewer"})
	}
	cleanEmail, err := domain.ValidateEmail(email)
	if err != nil {
		return nil, err
	}
	target, err := s.users.GetByEmail(ctx, s.pool, cleanEmail)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Guard against demoting the sole project owner.
	if role != domain.ProjectRoleOwner {
		if existingRole, err := s.projects.GetMemberRole(ctx, tx, project.ID, target.ID); err == nil && existingRole == domain.ProjectRoleOwner {
			owners, err := s.projects.CountOwners(ctx, tx, project.ID)
			if err != nil {
				return nil, err
			}
			if owners <= 1 {
				return nil, domain.NewValidationError("cannot demote the last project owner", nil)
			}
		}
	}

	member, err := s.projects.UpsertMember(ctx, tx, project.ID, target.ID, role)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "member.updated", "project_member", target.ID.String(), map[string]any{
		"email": target.Email, "role": role,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return member, nil
}

func (s *ProjectService) RemoveMember(ctx context.Context, actor domain.Actor, slug string, targetUserID uuid.UUID) error {
	project, _, err := s.Authorize(ctx, actor, slug, domain.ProjectRoleOwner)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existingRole, err := s.projects.GetMemberRole(ctx, tx, project.ID, targetUserID)
	if err != nil {
		return err
	}
	if existingRole == domain.ProjectRoleOwner {
		owners, err := s.projects.CountOwners(ctx, tx, project.ID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return domain.NewValidationError("cannot remove the last project owner", nil)
		}
	}

	if err := s.projects.RemoveMember(ctx, tx, project.ID, targetUserID); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, &project.ID, "user", &actor.UserID, actor.Email, "member.removed", "project_member", targetUserID.String(), nil, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
