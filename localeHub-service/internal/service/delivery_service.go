package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
)

type DeliveryService struct {
	pool     *pgxpool.Pool
	projects *repository.ProjectRepo
	releases *repository.ReleaseRepo
	apiKeys  *APIKeyService
}

func NewDeliveryService(
	pool *pgxpool.Pool,
	projects *repository.ProjectRepo,
	releases *repository.ReleaseRepo,
	apiKeys *APIKeyService,
) *DeliveryService {
	return &DeliveryService{
		pool:     pool,
		projects: projects,
		releases: releases,
		apiKeys:  apiKeys,
	}
}

func (s *DeliveryService) GetLatestMetadata(ctx context.Context, slug, rawAPIKey string) (*repository.DeliveryMetadataPayload, error) {
	project, err := s.projects.GetBySlug(ctx, s.pool, slug)
	if err != nil {
		return nil, err
	}
	if err := s.apiKeys.AuthorizeDelivery(ctx, project.ID, project.IsPublicDelivery, rawAPIKey); err != nil {
		return nil, err
	}
	if project.LatestReleaseVersion == 0 {
		return nil, domain.ErrNotFound
	}
	return s.releases.GetDeliveryLatestMetadata(ctx, s.pool, slug)
}

func (s *DeliveryService) GetLatestTranslation(ctx context.Context, slug, localeCode, rawAPIKey string) (*repository.DeliveryPayload, error) {
	project, err := s.projects.GetBySlug(ctx, s.pool, slug)
	if err != nil {
		return nil, err
	}
	if err := s.apiKeys.AuthorizeDelivery(ctx, project.ID, project.IsPublicDelivery, rawAPIKey); err != nil {
		return nil, err
	}
	if project.LatestReleaseVersion == 0 {
		return nil, domain.ErrNotFound
	}
	return s.releases.GetDeliveryLatestTranslation(ctx, s.pool, slug, localeCode)
}

func (s *DeliveryService) GetVersionTranslation(ctx context.Context, slug string, version int, localeCode, rawAPIKey string) (*repository.DeliveryPayload, error) {
	project, err := s.projects.GetBySlug(ctx, s.pool, slug)
	if err != nil {
		return nil, err
	}
	if err := s.apiKeys.AuthorizeDelivery(ctx, project.ID, project.IsPublicDelivery, rawAPIKey); err != nil {
		return nil, err
	}
	if version < 1 {
		return nil, domain.NewValidationError("release version must be a positive integer", nil)
	}
	return s.releases.GetDeliveryVersionTranslation(ctx, s.pool, slug, version, localeCode)
}
