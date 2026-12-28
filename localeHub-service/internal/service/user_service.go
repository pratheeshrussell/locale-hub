package service

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
)

type UserService struct {
	pool   *pgxpool.Pool
	users  *repository.UserRepo
	audits *repository.AuditRepo
}

func NewUserService(pool *pgxpool.Pool, users *repository.UserRepo, audits *repository.AuditRepo) *UserService {
	return &UserService{pool: pool, users: users, audits: audits}
}

func (s *UserService) List(ctx context.Context, actor domain.Actor) ([]domain.User, error) {
	if actor.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, domain.ErrForbidden
	}
	return s.users.List(ctx, s.pool)
}

func (s *UserService) Create(ctx context.Context, actor domain.Actor, email, name, password, globalRole string) (*domain.User, error) {
	if actor.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, domain.ErrForbidden
	}
	cleanEmail, err := domain.ValidateEmail(email)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, domain.NewValidationError("name must be between 1 and 120 characters", map[string]string{"name": "required"})
	}
	if len(password) < 8 {
		return nil, domain.NewValidationError("password must be at least 8 characters", map[string]string{"password": "minimum 8 characters"})
	}
	if globalRole == "" {
		globalRole = domain.GlobalRoleUser
	}
	if globalRole != domain.GlobalRoleSuperAdmin && globalRole != domain.GlobalRoleUser {
		return nil, domain.NewValidationError("invalid global role", map[string]string{"globalRole": "must be super_admin or user"})
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u, err := s.users.Create(ctx, tx, cleanEmail, name, hash, globalRole)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &actor.UserID, actor.Email, "user.created", "user", u.ID.String(), map[string]any{
		"email": u.Email, "globalRole": u.GlobalRole,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *UserService) Update(ctx context.Context, actor domain.Actor, targetID uuid.UUID, name, globalRole string, isActive bool) (*domain.User, error) {
	if actor.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, domain.ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, domain.NewValidationError("name must be between 1 and 120 characters", map[string]string{"name": "required"})
	}
	if globalRole != domain.GlobalRoleSuperAdmin && globalRole != domain.GlobalRoleUser {
		return nil, domain.NewValidationError("invalid global role", map[string]string{"globalRole": "must be super_admin or user"})
	}
	if targetID == actor.UserID && (!isActive || globalRole != domain.GlobalRoleSuperAdmin) {
		return nil, domain.NewValidationError("cannot deactivate or demote your own super_admin account", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u, err := s.users.Update(ctx, tx, targetID, name, globalRole, isActive)
	if err != nil {
		return nil, err
	}
	if !isActive {
		_ = s.users.RevokeAllUserRefreshTokens(ctx, tx, targetID)
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &actor.UserID, actor.Email, "user.updated", "user", u.ID.String(), map[string]any{
		"globalRole": u.GlobalRole, "isActive": u.IsActive,
	}, actor.IPAddress); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *UserService) Delete(ctx context.Context, actor domain.Actor, targetID uuid.UUID) error {
	if actor.GlobalRole != domain.GlobalRoleSuperAdmin {
		return domain.ErrForbidden
	}
	if targetID == actor.UserID {
		return domain.NewValidationError("cannot delete your own account", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u, err := s.users.GetByID(ctx, tx, targetID)
	if err != nil {
		return err
	}
	if err := s.users.Delete(ctx, tx, targetID); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &actor.UserID, actor.Email, "user.deleted", "user", targetID.String(), map[string]any{
		"email": u.Email,
	}, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
