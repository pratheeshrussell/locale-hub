package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
)

type AuthTokens struct {
	AccessToken      string      `json:"accessToken"`
	ExpiresAt        time.Time   `json:"expiresAt"`
	RefreshToken     string      `json:"-"`
	RefreshExpiresAt time.Time   `json:"-"`
	User             domain.User `json:"user"`
}

type AuthService struct {
	pool       *pgxpool.Pool
	users      *repository.UserRepo
	audits     *repository.AuditRepo
	jwt        *security.JWTManager
	refreshTTL time.Duration
}

func NewAuthService(pool *pgxpool.Pool, users *repository.UserRepo, audits *repository.AuditRepo, jwt *security.JWTManager, refreshTTL time.Duration) *AuthService {
	return &AuthService{
		pool:       pool,
		users:      users,
		audits:     audits,
		jwt:        jwt,
		refreshTTL: refreshTTL,
	}
}

func (s *AuthService) NeedsSetup(ctx context.Context) (bool, error) {
	count, err := s.users.Count(ctx, s.pool)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

func (s *AuthService) BootstrapAdminIfConfigured(ctx context.Context, email, name, password string) (bool, error) {
	if email == "" || password == "" {
		return false, nil
	}
	email, err := domain.ValidateEmail(email)
	if err != nil {
		return false, fmt.Errorf("invalid BOOTSTRAP_ADMIN_EMAIL: %w", err)
	}
	if name == "" {
		name = "Admin"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Advisory lock prevents race during bootstrap if multiple instances start.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7483920145123499)`); err != nil {
		return false, err
	}
	count, err := s.users.Count(ctx, tx)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return false, fmt.Errorf("invalid BOOTSTRAP_ADMIN_PASSWORD: %w", err)
	}
	user, err := s.users.Create(ctx, tx, email, name, hash, domain.GlobalRoleSuperAdmin)
	if err != nil {
		return false, err
	}
	if err := s.audits.Record(ctx, tx, nil, "system", nil, "bootstrap", "user.created", "user", user.ID.String(), map[string]any{
		"email": user.Email, "globalRole": user.GlobalRole,
	}, ""); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (s *AuthService) SetupInitialAdmin(ctx context.Context, email, name, password, userAgent, ip string) (*AuthTokens, error) {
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

	hash, err := security.HashPassword(password)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7483920145123499)`); err != nil {
		return nil, err
	}
	count, err := s.users.Count(ctx, tx)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, domain.NewConflictError("already_initialized", "initial admin setup has already been completed", nil)
	}

	user, err := s.users.Create(ctx, tx, cleanEmail, name, hash, domain.GlobalRoleSuperAdmin)
	if err != nil {
		return nil, err
	}
	tokens, err := s.issueTokens(ctx, tx, user, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &user.ID, user.Email, "auth.setup", "user", user.ID.String(), map[string]any{
		"email": user.Email,
	}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *AuthService) Login(ctx context.Context, email, password, userAgent, ip string) (*AuthTokens, error) {
	cleanEmail, err := domain.ValidateEmail(email)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	user, err := s.users.GetByEmail(ctx, s.pool, cleanEmail)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	if !user.IsActive {
		return nil, domain.ErrUnauthorized
	}
	ok, err := security.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		return nil, domain.ErrUnauthorized
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tokens, err := s.issueTokens(ctx, tx, user, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &user.ID, user.Email, "auth.login", "user", user.ID.String(), nil, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken, userAgent, ip string) (*AuthTokens, error) {
	if rawRefreshToken == "" {
		return nil, domain.ErrUnauthorized
	}
	hash := security.SHA256Hex(rawRefreshToken)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rt, err := s.users.GetRefreshTokenByHash(ctx, tx, hash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}

	// Token reuse detection: if an already-revoked token is presented, revoke all tokens for this user.
	if rt.RevokedAt != nil {
		_ = s.users.RevokeAllUserRefreshTokens(ctx, tx, rt.UserID)
		_ = tx.Commit(ctx)
		return nil, domain.ErrUnauthorized
	}
	if time.Now().UTC().After(rt.ExpiresAt) {
		_ = s.users.RevokeRefreshToken(ctx, tx, rt.ID)
		_ = tx.Commit(ctx)
		return nil, domain.ErrUnauthorized
	}

	user, err := s.users.GetByID(ctx, tx, rt.UserID)
	if err != nil || !user.IsActive {
		return nil, domain.ErrUnauthorized
	}

	if err := s.users.RevokeRefreshToken(ctx, tx, rt.ID); err != nil {
		return nil, err
	}

	tokens, err := s.issueTokens(ctx, tx, user, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	if rawRefreshToken == "" {
		return nil
	}
	return s.users.RevokeRefreshTokenByHash(ctx, s.pool, security.SHA256Hex(rawRefreshToken))
}

func (s *AuthService) GetMe(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	user, err := s.users.GetByID(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, domain.ErrUnauthorized
	}
	return user, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, actor domain.Actor, currentPassword, newPassword string) error {
	if len(newPassword) < 8 {
		return domain.NewValidationError("new password must be at least 8 characters", map[string]string{"newPassword": "minimum 8 characters"})
	}
	user, err := s.users.GetByID(ctx, s.pool, actor.UserID)
	if err != nil {
		return err
	}
	ok, err := security.VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil || !ok {
		return domain.NewValidationError("current password is incorrect", map[string]string{"currentPassword": "incorrect"})
	}
	newHash, err := security.HashPassword(newPassword)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.users.UpdatePassword(ctx, tx, actor.UserID, newHash); err != nil {
		return err
	}
	if err := s.users.RevokeAllUserRefreshTokens(ctx, tx, actor.UserID); err != nil {
		return err
	}
	if err := s.audits.Record(ctx, tx, nil, "user", &actor.UserID, actor.Email, "auth.password_changed", "user", actor.UserID.String(), nil, actor.IPAddress); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *AuthService) issueTokens(ctx context.Context, db repository.DBTX, user *domain.User, userAgent, ip string) (*AuthTokens, error) {
	accessToken, accessExp, err := s.jwt.Sign(user.ID, user.Email, user.Name, user.GlobalRole)
	if err != nil {
		return nil, err
	}
	rawRefresh, refreshHash, err := security.GenerateOpaqueToken()
	if err != nil {
		return nil, err
	}
	refreshExp := time.Now().UTC().Add(s.refreshTTL)
	if err := s.users.CreateRefreshToken(ctx, db, user.ID, refreshHash, refreshExp, userAgent, ip); err != nil {
		return nil, err
	}
	return &AuthTokens{
		AccessToken:      accessToken,
		ExpiresAt:        accessExp,
		RefreshToken:     rawRefresh,
		RefreshExpiresAt: refreshExp,
		User:             *user,
	}, nil
}
