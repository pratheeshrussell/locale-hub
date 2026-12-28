package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type AuditService struct {
	pool     *pgxpool.Pool
	projects *ProjectService
	audits   *repository.AuditRepo
}

func NewAuditService(pool *pgxpool.Pool, projects *ProjectService, audits *repository.AuditRepo) *AuditService {
	return &AuditService{pool: pool, projects: projects, audits: audits}
}

func (s *AuditService) ListForProject(ctx context.Context, actor domain.Actor, slug, action string, page, limit int) ([]domain.AuditLog, int, error) {
	project, _, err := s.projects.Authorize(ctx, actor, slug, domain.ProjectRoleViewer)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.audits.List(ctx, s.pool, &project.ID, action, limit, (page-1)*limit)
}

func (s *AuditService) ListGlobal(ctx context.Context, actor domain.Actor, action string, page, limit int) ([]domain.AuditLog, int, error) {
	if actor.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, 0, domain.ErrForbidden
	}
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.audits.List(ctx, s.pool, nil, action, limit, (page-1)*limit)
}
