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

type UserRepo struct{}

func NewUserRepo() *UserRepo { return &UserRepo{} }

func (r *UserRepo) Count(ctx context.Context, db DBTX) (int, error) {
	var count int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (r *UserRepo) Create(ctx context.Context, db DBTX, email, name, passwordHash, globalRole string) (*domain.User, error) {
	var u domain.User
	err := db.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, global_role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, name, password_hash, global_role, is_active, created_at, updated_at
	`, email, name, passwordHash, globalRole).Scan(
		&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.GlobalRole, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, domain.NewConflictError("email_exists", "a user with this email already exists", nil)
		}
		return nil, fmt.Errorf("create user: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, db DBTX, email string) (*domain.User, error) {
	var u domain.User
	err := db.QueryRow(ctx, `
		SELECT id, email, name, password_hash, global_role, is_active, created_at, updated_at
		FROM users WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.GlobalRole, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) GetByID(ctx context.Context, db DBTX, id uuid.UUID) (*domain.User, error) {
	var u domain.User
	err := db.QueryRow(ctx, `
		SELECT id, email, name, password_hash, global_role, is_active, created_at, updated_at
		FROM users WHERE id = $1
	`, id).Scan(
		&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.GlobalRole, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) List(ctx context.Context, db DBTX) ([]domain.User, error) {
	rows, err := db.Query(ctx, `
		SELECT id, email, name, password_hash, global_role, is_active, created_at, updated_at
		FROM users ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.GlobalRole, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *UserRepo) Update(ctx context.Context, db DBTX, id uuid.UUID, name, globalRole string, isActive bool) (*domain.User, error) {
	var u domain.User
	err := db.QueryRow(ctx, `
		UPDATE users
		SET name = $2, global_role = $3, is_active = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, email, name, password_hash, global_role, is_active, created_at, updated_at
	`, id, name, globalRole, isActive).Scan(
		&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.GlobalRole, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update user: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) UpdatePassword(ctx context.Context, db DBTX, id uuid.UUID, passwordHash string) error {
	tag, err := db.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, passwordHash)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *UserRepo) Delete(ctx context.Context, db DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Refresh Tokens

func (r *UserRepo) CreateRefreshToken(ctx context.Context, db DBTX, userID uuid.UUID, tokenHash string, expiresAt time.Time, userAgent, ip string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at, user_agent, ip_address)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, tokenHash, expiresAt, userAgent, ip)
	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

func (r *UserRepo) GetRefreshTokenByHash(ctx context.Context, db DBTX, tokenHash string) (*domain.RefreshToken, error) {
	var rt domain.RefreshToken
	err := db.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, revoked_at, user_agent, ip_address, created_at
		FROM refresh_tokens WHERE token_hash = $1
	`, tokenHash).Scan(
		&rt.ID, &rt.UserID, &rt.TokenHash, &rt.ExpiresAt, &rt.RevokedAt, &rt.UserAgent, &rt.IPAddress, &rt.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get refresh token: %w", err)
	}
	return &rt, nil
}

func (r *UserRepo) RevokeRefreshToken(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	return err
}

func (r *UserRepo) RevokeRefreshTokenByHash(ctx context.Context, db DBTX, tokenHash string) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	return err
}

func (r *UserRepo) RevokeAllUserRefreshTokens(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}
