package store

import (
	"context"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type authStore struct {
	db DBTX
}

var _ domain.AuthStore = (*authStore)(nil)

func (s *authStore) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	var u domain.User
	err := s.db.QueryRow(ctx, `
		SELECT id, email, full_name, password_hash, role, email_verified_at, deleted_at, created_at, updated_at
		FROM users
		WHERE email = $1 AND deleted_at IS NULL
	`, email).Scan(&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.Role, &u.EmailVerifiedAt, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &u, nil
}

func (s *authStore) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var u domain.User
	err := s.db.QueryRow(ctx, `
		SELECT id, email, full_name, password_hash, role, email_verified_at, deleted_at, created_at, updated_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.Role, &u.EmailVerifiedAt, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &u, nil
}

func (s *authStore) CreateUser(ctx context.Context, user *domain.User) error {
	if user == nil {
		return fmt.Errorf("%w: user must not be nil", domain.ErrInvalidInput)
	}
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	if user.Role == "" {
		user.Role = "owner"
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO users (id, email, full_name, password_hash, role, email_verified_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at, updated_at
	`, user.ID, user.Email, user.FullName, user.PasswordHash, user.Role, user.EmailVerifiedAt).Scan(&user.CreatedAt, &user.UpdatedAt)
	return mapDBError(err)
}

func (s *authStore) UpdateUser(ctx context.Context, user *domain.User) error {
	if user == nil || user.ID == uuid.Nil {
		return fmt.Errorf("%w: invalid user", domain.ErrInvalidInput)
	}
	err := s.db.QueryRow(ctx, `
		UPDATE users
		SET full_name = $2, password_hash = $3, email_verified_at = $4, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING updated_at
	`, user.ID, user.FullName, user.PasswordHash, user.EmailVerifiedAt).Scan(&user.UpdatedAt)
	return mapDBError(err)
}

func (s *authStore) SoftDeleteUser(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE users
		SET deleted_at = COALESCE(deleted_at, now()), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *authStore) CreateSession(ctx context.Context, sess *domain.AuthSession) error {
	if sess == nil {
		return fmt.Errorf("%w: session must not be nil", domain.ErrInvalidInput)
	}
	if sess.ID == uuid.Nil {
		sess.ID = uuid.New()
	}
	var ua, ip *string
	if sess.UserAgent != "" {
		ua = &sess.UserAgent
	}
	if sess.IPAddress != "" {
		ip = &sess.IPAddress
	}
	var tenantID *uuid.UUID
	if sess.TenantID != uuid.Nil {
		t := sess.TenantID
		tenantID = &t
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO auth_sessions (id, user_id, tenant_id, token_hash, expires_at, revoked_at, user_agent, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING created_at
	`, sess.ID, sess.UserID, tenantID, sess.TokenHash, sess.ExpiresAt, sess.RevokedAt, ua, ip).Scan(&sess.CreatedAt)
	return mapDBError(err)
}

func (s *authStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*domain.AuthSession, error) {
	var sess domain.AuthSession
	var tenantID *uuid.UUID
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, tenant_id, token_hash, expires_at, revoked_at,
		       COALESCE(user_agent, ''), COALESCE(ip_address, ''), created_at
		FROM auth_sessions
		WHERE token_hash = $1
	`, tokenHash).Scan(
		&sess.ID,
		&sess.UserID,
		&tenantID,
		&sess.TokenHash,
		&sess.ExpiresAt,
		&sess.RevokedAt,
		&sess.UserAgent,
		&sess.IPAddress,
		&sess.CreatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	if tenantID != nil {
		sess.TenantID = *tenantID
	}
	return &sess, nil
}

func (s *authStore) RevokeSession(ctx context.Context, tokenHash string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE auth_sessions
		SET revoked_at = COALESCE(revoked_at, now())
		WHERE token_hash = $1
	`, tokenHash)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *authStore) RevokeAllUserSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE auth_sessions
		SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID)
	return mapDBError(err)
}
