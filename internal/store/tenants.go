package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type tenantStore struct {
	store *PGStore
	db    DBTX
}

var _ domain.TenantStore = (*tenantStore)(nil)

func (s *tenantStore) CreateTenant(ctx context.Context, tenant *domain.Tenant) error {
	if tenant == nil {
		return fmt.Errorf("%w: tenant must not be nil", domain.ErrInvalidInput)
	}
	if tenant.ID == uuid.Nil {
		tenant.ID = uuid.New()
	}
	if tenant.Plan == "" {
		tenant.Plan = "personal"
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO tenants (id, name, slug, plan)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at, updated_at
	`, tenant.ID, tenant.Name, tenant.Slug, tenant.Plan).Scan(&tenant.CreatedAt, &tenant.UpdatedAt)
	return mapDBError(err)
}

func (s *tenantStore) GetTenant(ctx context.Context, tenantID uuid.UUID) (*domain.Tenant, error) {
	var t domain.Tenant
	err := s.db.QueryRow(ctx, `
		SELECT id, name, slug, plan, created_at, updated_at
		FROM tenants
		WHERE id = $1
	`, tenantID).Scan(&t.ID, &t.Name, &t.Slug, &t.Plan, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &t, nil
}

func (s *tenantStore) CreateMembership(ctx context.Context, m *domain.TenantMembership) error {
	if m == nil {
		return fmt.Errorf("%w: membership must not be nil", domain.ErrInvalidInput)
	}
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	if m.Role == "" {
		m.Role = "owner"
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO tenant_memberships (id, tenant_id, user_id, role)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
	`, m.ID, m.TenantID, m.UserID, m.Role).Scan(&m.CreatedAt)
	return mapDBError(err)
}

func (s *tenantStore) GetUserPrimaryTenant(ctx context.Context, userID uuid.UUID) (*domain.Tenant, *domain.TenantMembership, error) {
	var t domain.Tenant
	var m domain.TenantMembership
	err := s.db.QueryRow(ctx, `
		SELECT t.id, t.name, t.slug, t.plan, t.created_at, t.updated_at,
		       tm.id, tm.tenant_id, tm.user_id, tm.role, tm.created_at
		FROM tenant_memberships tm
		JOIN tenants t ON t.id = tm.tenant_id
		WHERE tm.user_id = $1
		ORDER BY tm.created_at ASC
		LIMIT 1
	`, userID).Scan(
		&t.ID, &t.Name, &t.Slug, &t.Plan, &t.CreatedAt, &t.UpdatedAt,
		&m.ID, &m.TenantID, &m.UserID, &m.Role, &m.CreatedAt,
	)
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	return &t, &m, nil
}

func (s *tenantStore) CreateEmailVerificationToken(ctx context.Context, tok *domain.VerificationToken) error {
	if tok == nil {
		return fmt.Errorf("%w: token must not be nil", domain.ErrInvalidInput)
	}
	if tok.ID == uuid.Nil {
		tok.ID = uuid.New()
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO email_verification_tokens (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
	`, tok.ID, tok.UserID, tok.TokenHash, tok.ExpiresAt).Scan(&tok.CreatedAt)
	return mapDBError(err)
}

func (s *tenantStore) ConsumeEmailVerificationToken(ctx context.Context, tokenHash string) (*domain.User, error) {
	var user *domain.User
	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		pgTx := tx.(*PGStore)
		var tokID, userID uuid.UUID
		err := pgTx.db.QueryRow(ctx, `
			UPDATE email_verification_tokens
			SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING id, user_id
		`, tokenHash).Scan(&tokID, &userID)
		if err != nil {
			return mapDBError(err)
		}
		if _, err := pgTx.db.Exec(ctx, `
			UPDATE users
			SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL
		`, userID); err != nil {
			return mapDBError(err)
		}
		u, err := tx.Auth().GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		user = u
		return nil
	})
	return user, err
}

func (s *tenantStore) CreatePasswordResetToken(ctx context.Context, tok *domain.VerificationToken) error {
	if tok == nil {
		return fmt.Errorf("%w: token must not be nil", domain.ErrInvalidInput)
	}
	if tok.ID == uuid.Nil {
		tok.ID = uuid.New()
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO password_reset_tokens (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
	`, tok.ID, tok.UserID, tok.TokenHash, tok.ExpiresAt).Scan(&tok.CreatedAt)
	return mapDBError(err)
}

func (s *tenantStore) ConsumePasswordResetToken(ctx context.Context, tokenHash, newPasswordHash string) (*domain.User, error) {
	var user *domain.User
	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		pgTx := tx.(*PGStore)
		var tokID, userID uuid.UUID
		err := pgTx.db.QueryRow(ctx, `
			UPDATE password_reset_tokens
			SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING id, user_id
		`, tokenHash).Scan(&tokID, &userID)
		if err != nil {
			return mapDBError(err)
		}
		if _, err := pgTx.db.Exec(ctx, `
			UPDATE users
			SET password_hash = $2, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL
		`, userID, newPasswordHash); err != nil {
			return mapDBError(err)
		}
		if err := tx.Auth().RevokeAllUserSessions(ctx, userID); err != nil {
			return err
		}
		u, err := tx.Auth().GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		user = u
		return nil
	})
	return user, err
}

func (s *tenantStore) ExportTenantData(ctx context.Context, tenantID, userID uuid.UUID) (*domain.AccountExport, []string, error) {
	var export domain.AccountExport
	var objectKeys []string

	err := s.store.WithTenantTx(ctx, tenantID, func(tx domain.Store) error {
		u, err := tx.Auth().GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		t, err := tx.Tenants().GetTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		export = domain.AccountExport{
			ExportedAt:   time.Now().UTC(),
			User:         *u,
			Tenant:       *t,
			Skills:       []domain.CandidateSkill{},
			Projects:     []domain.CandidateProject{},
			Education:    []domain.CandidateEducation{},
			Experience:   []domain.CandidateExperience{},
			Resumes:      []domain.ResumeVersion{},
			Applications: []domain.Application{},
		}

		pgTx := tx.(*PGStore)
		var candID uuid.UUID
		err = pgTx.db.QueryRow(ctx, `
			SELECT id FROM candidate_profiles WHERE tenant_id = $1 AND user_id = $2 LIMIT 1
		`, tenantID, userID).Scan(&candID)
		if err == nil && candID != uuid.Nil {
			if prof, err := tx.Candidates().GetPrimaryProfile(ctx); err == nil && prof.TenantID == tenantID {
				export.Profile = prof
			}
			if prefs, err := tx.Candidates().GetPreferences(ctx, candID); err == nil {
				export.Preferences = prefs
			}
			if skills, err := tx.Onboarding().ListSkills(ctx, tenantID, candID, nil); err == nil && skills != nil {
				export.Skills = skills
			}
			if projs, err := tx.Onboarding().ListProjects(ctx, tenantID, candID, nil); err == nil && projs != nil {
				export.Projects = projs
			}
			if edus, err := tx.Onboarding().ListEducation(ctx, tenantID, candID, nil); err == nil && edus != nil {
				export.Education = edus
			}
			if exps, err := tx.Onboarding().ListExperience(ctx, tenantID, candID, nil); err == nil && exps != nil {
				export.Experience = exps
			}
			if resumes, err := tx.Resumes().ListResumes(ctx, candID); err == nil && resumes != nil {
				export.Resumes = resumes
			}
			if apps, _, err := tx.Applications().ListApplications(ctx, candID, domain.ApplicationFilter{Limit: 1000}); err == nil && apps != nil {
				export.Applications = apps
			}
			if docs, err := tx.Onboarding().ListResumeDocuments(ctx, tenantID, candID); err == nil {
				for _, d := range docs {
					if d.ObjectKey != "" {
						objectKeys = append(objectKeys, d.ObjectKey)
					}
				}
			}
		} else if !errors.Is(mapDBError(err), domain.ErrNotFound) {
			return mapDBError(err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &export, objectKeys, nil
}

func (s *tenantStore) DeleteTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	var objectKeys []string
	err := s.store.WithTenantTx(ctx, tenantID, func(tx domain.Store) error {
		pgTx := tx.(*PGStore)

		// Collect object keys for cleanup before cascading delete.
		rows, err := pgTx.db.Query(ctx, `
			SELECT object_key FROM resume_documents WHERE tenant_id = $1
		`, tenantID)
		if err != nil {
			return mapDBError(err)
		}
		for rows.Next() {
			var k string
			if scanErr := rows.Scan(&k); scanErr == nil && k != "" {
				objectKeys = append(objectKeys, k)
			}
		}
		rows.Close()

		// Also collect legacy resume_versions storage paths if any.
		vRows, err := pgTx.db.Query(ctx, `
			SELECT storage_path FROM resume_versions WHERE tenant_id = $1
		`, tenantID)
		if err == nil {
			for vRows.Next() {
				var p string
				if scanErr := vRows.Scan(&p); scanErr == nil && p != "" {
					objectKeys = append(objectKeys, p)
				}
			}
			vRows.Close()
		}

		if err := tx.Auth().RevokeAllUserSessions(ctx, userID); err != nil {
			return err
		}
		if _, err := pgTx.db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID); err != nil {
			return mapDBError(err)
		}
		if _, err := pgTx.db.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			return mapDBError(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return objectKeys, nil
}

// marshalStringSlice is a small helper for JSONB string array columns.
func marshalStringSlice(in []string) json.RawMessage {
	if in == nil {
		return json.RawMessage(`[]`)
	}
	b, err := json.Marshal(in)
	if err != nil {
		return json.RawMessage(`[]`)
	}
	return b
}
