package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	DefaultBcryptCost = 12
	SessionCookieName = "internpilot_session"
	tokenByteLen      = 32
)

type ctxKey int

const (
	ctxUserKey ctxKey = iota + 1
	ctxSessionKey
	ctxTokenKey
)

// Service manages single-user authentication, password hashing, and CSPRNG sessions.
type Service struct {
	store        domain.Store
	sessionTTL   time.Duration
	cookieSecure bool
	bcryptCost   int
	nowFn        func() time.Time
}

// NewService constructs an auth Service.
func NewService(store domain.Store, sessionTTL time.Duration, cookieSecure bool) *Service {
	if sessionTTL <= 0 {
		sessionTTL = 7 * 24 * time.Hour
	}
	return &Service{
		store:        store,
		sessionTTL:   sessionTTL,
		cookieSecure: cookieSecure,
		bcryptCost:   DefaultBcryptCost,
		nowFn:        time.Now,
	}
}

// CookieSecure reports whether session cookies should set the Secure attribute.
func (s *Service) CookieSecure() bool {
	return s.cookieSecure
}

// HashPassword hashes a plaintext password with bcrypt (cost >= 12).
func (s *Service) HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", fmt.Errorf("%w: password must be at least 8 characters", domain.ErrInvalidInput)
	}
	cost := s.bcryptCost
	if cost < DefaultBcryptCost {
		cost = DefaultBcryptCost
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hashed), nil
}

// VerifyPassword compares a bcrypt hash against a plaintext password.
func VerifyPassword(hash, password string) error {
	if hash == "" || password == "" {
		return domain.ErrUnauthorized
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return domain.ErrUnauthorized
	}
	return nil
}

// GenerateSessionToken returns a 32-byte CSPRNG token and its SHA-256 hex digest.
func GenerateSessionToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, tokenByteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	return rawToken, HashToken(rawToken), nil
}

// HashToken returns the SHA-256 hex digest of a raw session token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// EnsureBootstrapUser creates the initial owner account if configured and not yet present.
func (s *Service) EnsureBootstrapUser(ctx context.Context, email, password string) (*domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, nil
	}
	existing, err := s.store.Auth().GetUserByEmail(ctx, email)
	if err == nil && existing != nil {
		return existing, nil
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	hash, err := s.HashPassword(password)
	if err != nil {
		return nil, err
	}
	now := s.nowFn().UTC()
	user := &domain.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: hash,
		Role:         "owner",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.Auth().CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// RegisterResult holds the created user, personal tenant, session, and verification token.
type RegisterResult struct {
	User              *domain.User
	Tenant            *domain.Tenant
	Session           *domain.AuthSession
	RawSessionToken   string
	VerificationToken string
}

// Register creates a new user, personal tenant, owner membership, empty candidate profile & preferences,
// an active session, and an email verification token.
func (s *Service) Register(ctx context.Context, email, password, fullName, userAgent, ipAddr string) (*RegisterResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullName = strings.TrimSpace(fullName)
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("%w: valid email is required", domain.ErrInvalidInput)
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Auth().GetUserByEmail(ctx, email); err == nil {
		return nil, fmt.Errorf("%w: account already exists", domain.ErrConflict)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	rawSessToken, sessHash, err := GenerateSessionToken()
	if err != nil {
		return nil, err
	}
	rawVerifyToken, verifyHash, err := GenerateSessionToken()
	if err != nil {
		return nil, err
	}

	now := s.nowFn().UTC()
	userID := uuid.New()
	tenantID := uuid.New()
	candID := uuid.New()

	var fnPtr *string
	if fullName != "" {
		fnPtr = &fullName
	}

	user := &domain.User{
		ID:           userID,
		Email:        email,
		FullName:     fnPtr,
		PasswordHash: hash,
		Role:         "owner",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	tenantName := "Personal Workspace"
	if fullName != "" {
		tenantName = fullName + "'s Workspace"
	}
	tenant := &domain.Tenant{
		ID:        tenantID,
		Name:      tenantName,
		Slug:      "u-" + strings.ReplaceAll(userID.String(), "-", "")[:16],
		Plan:      "personal",
		CreatedAt: now,
		UpdatedAt: now,
	}
	membership := &domain.TenantMembership{
		ID:        uuid.New(),
		TenantID:  tenantID,
		UserID:    userID,
		Role:      "owner",
		CreatedAt: now,
	}
	sess := &domain.AuthSession{
		ID:        uuid.New(),
		UserID:    userID,
		TenantID:  tenantID,
		TokenHash: sessHash,
		ExpiresAt: now.Add(s.sessionTTL),
		UserAgent: userAgent,
		IPAddress: ipAddr,
		CreatedAt: now,
	}

	err = s.store.WithTx(ctx, func(tx domain.Store) error {
		if err := tx.Auth().CreateUser(ctx, user); err != nil {
			return err
		}
		if tx.Tenants() != nil {
			if err := tx.Tenants().CreateTenant(ctx, tenant); err != nil {
				return err
			}
			if err := tx.Tenants().CreateMembership(ctx, membership); err != nil {
				return err
			}
			if err := tx.Tenants().CreateEmailVerificationToken(ctx, &domain.VerificationToken{
				ID:        uuid.New(),
				UserID:    userID,
				TokenHash: verifyHash,
				ExpiresAt: now.Add(24 * time.Hour),
				CreatedAt: now,
			}); err != nil {
				return err
			}
		}
		if tx.Candidates() != nil {
			if err := tx.Candidates().UpsertProfile(ctx, &domain.CandidateProfile{
				ID:                 candID,
				TenantID:           tenantID,
				UserID:             userID,
				FullName:           fullName,
				Email:              email,
				Skills:             []string{},
				TechnicalInterests: []string{},
			}); err != nil {
				return err
			}
			if err := tx.Candidates().UpsertPreferences(ctx, &domain.Preferences{
				ID:                      uuid.New(),
				TenantID:                tenantID,
				CandidateID:             candID,
				StipendCurrency:         "INR",
				CurrencyConversionRates: map[string]float64{"USD": 83.5},
				PreferredCities:         []string{},
				AllowedWorkModes:        []domain.WorkMode{domain.WorkModeRemote, domain.WorkModeHybrid, domain.WorkModeOnsite},
				PreferredRoles:          []string{},
				PreferredCompanyTiers:   []domain.CompanyTier{},
				AcceptedGraduationYears: []int{},
				MinRelevanceScore:       60,
				MaxDailyApplications:    10,
				ApplicationMode:         domain.ModeAssisted,
			}); err != nil {
				return err
			}
		}
		if err := tx.Auth().CreateSession(ctx, sess); err != nil {
			return err
		}
		if tx.Audit() != nil {
			details, _ := json.Marshal(map[string]any{"tenant_id": tenantID.String()})
			_ = tx.Audit().Record(ctx, &domain.AuditLog{
				ID:           uuid.New(),
				TenantID:     tenantID,
				ActorType:    "user",
				ActorID:      user.ID.String(),
				Action:       "auth.register",
				ResourceType: "user",
				ResourceID:   strPtr(user.ID.String()),
				IPAddress:    strPtrIfNonEmpty(ipAddr),
				Details:      details,
				CreatedAt:    now,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &RegisterResult{
		User:              user,
		Tenant:            tenant,
		Session:           sess,
		RawSessionToken:   rawSessToken,
		VerificationToken: rawVerifyToken,
	}, nil
}

// VerifyEmail validates an email verification token and marks the user's email as verified.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string) (*domain.User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, fmt.Errorf("%w: verification token is required", domain.ErrInvalidInput)
	}
	if s.store.Tenants() == nil {
		return nil, fmt.Errorf("%w: tenant store unavailable", domain.ErrInternal)
	}
	u, err := s.store.Tenants().ConsumeEmailVerificationToken(ctx, HashToken(rawToken))
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ForgotPassword issues a password reset token if the user exists, without leaking email existence.
func (s *Service) ForgotPassword(ctx context.Context, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || s.store.Tenants() == nil {
		return "", nil
	}
	u, err := s.store.Auth().GetUserByEmail(ctx, email)
	if err != nil || u == nil || u.DeletedAt != nil {
		return "", nil
	}
	rawTok, tokHash, err := GenerateSessionToken()
	if err != nil {
		return "", err
	}
	now := s.nowFn().UTC()
	if err := s.store.Tenants().CreatePasswordResetToken(ctx, &domain.VerificationToken{
		ID:        uuid.New(),
		UserID:    u.ID,
		TokenHash: tokHash,
		ExpiresAt: now.Add(1 * time.Hour),
		CreatedAt: now,
	}); err != nil {
		return "", err
	}
	return rawTok, nil
}

// ResetPassword validates a password reset token, updates the password hash, and revokes all sessions.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return fmt.Errorf("%w: reset token is required", domain.ErrInvalidInput)
	}
	hash, err := s.HashPassword(newPassword)
	if err != nil {
		return err
	}
	if s.store.Tenants() == nil {
		return fmt.Errorf("%w: tenant store unavailable", domain.ErrInternal)
	}
	_, err = s.store.Tenants().ConsumePasswordResetToken(ctx, HashToken(rawToken), hash)
	return err
}

// Login validates credentials and creates an expiring session backed by a SHA-256 token hash.
func (s *Service) Login(ctx context.Context, email, password, userAgent, ipAddr string) (string, *domain.AuthSession, *domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return "", nil, nil, domain.ErrUnauthorized
	}

	user, err := s.store.Auth().GetUserByEmail(ctx, email)
	if err != nil || user.DeletedAt != nil {
		return "", nil, nil, domain.ErrUnauthorized
	}
	if err := VerifyPassword(user.PasswordHash, password); err != nil {
		return "", nil, nil, domain.ErrUnauthorized
	}

	var tenantID uuid.UUID
	if s.store.Tenants() != nil {
		if t, _, err := s.store.Tenants().GetUserPrimaryTenant(ctx, user.ID); err == nil && t != nil {
			tenantID = t.ID
		}
	}

	rawToken, tokenHash, err := GenerateSessionToken()
	if err != nil {
		return "", nil, nil, err
	}
	now := s.nowFn().UTC()
	sess := &domain.AuthSession{
		ID:        uuid.New(),
		UserID:    user.ID,
		TenantID:  tenantID,
		TokenHash: tokenHash,
		ExpiresAt: now.Add(s.sessionTTL),
		UserAgent: userAgent,
		IPAddress: ipAddr,
		CreatedAt: now,
	}
	if err := s.store.Auth().CreateSession(ctx, sess); err != nil {
		return "", nil, nil, err
	}

	if s.store.Audit() != nil {
		details, _ := json.Marshal(map[string]any{"email": user.Email})
		_ = s.store.Audit().Record(ctx, &domain.AuditLog{
			ID:           uuid.New(),
			ActorType:    "user",
			ActorID:      user.ID.String(),
			Action:       "auth.login",
			ResourceType: "auth_session",
			ResourceID:   strPtr(sess.ID.String()),
			IPAddress:    strPtrIfNonEmpty(ipAddr),
			Details:      details,
			CreatedAt:    now,
		})
	}
	return rawToken, sess, user, nil
}

// Logout revokes the session associated with rawToken.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return domain.ErrUnauthorized
	}
	return s.store.Auth().RevokeSession(ctx, HashToken(rawToken))
}

// Authenticate validates a raw session token and returns the active user and session.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (*domain.User, *domain.AuthSession, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, nil, domain.ErrUnauthorized
	}
	sess, err := s.store.Auth().GetSessionByTokenHash(ctx, HashToken(rawToken))
	if err != nil {
		return nil, nil, domain.ErrUnauthorized
	}
	if sess.RevokedAt != nil || !sess.ExpiresAt.After(s.nowFn().UTC()) {
		return nil, nil, domain.ErrUnauthorized
	}
	user, err := s.store.Auth().GetUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, nil, domain.ErrUnauthorized
	}
	return user, sess, nil
}

// ExtractToken retrieves the session token from Authorization Bearer header or session cookie.
func ExtractToken(r *http.Request) string {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) > 7 && strings.EqualFold(authz[:7], "Bearer ") {
		if tok := strings.TrimSpace(authz[7:]); tok != "" {
			return tok
		}
	}
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if tok := strings.TrimSpace(cookie.Value); tok != "" {
			return tok
		}
	}
	return ""
}

// SetSessionCookie writes the HttpOnly session cookie to the response.
func SetSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session cookie on the client.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// RequireAuth enforces session/bearer authentication and stores user & session in context.
func RequireAuth(svc *Service, onUnauthorized func(w http.ResponseWriter, r *http.Request)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := ExtractToken(r)
			if raw == "" {
				onUnauthorized(w, r)
				return
			}
			user, sess, err := svc.Authenticate(r.Context(), raw)
			if err != nil {
				onUnauthorized(w, r)
				return
			}
			ctx := context.WithValue(r.Context(), ctxUserKey, user)
			ctx = context.WithValue(ctx, ctxSessionKey, sess)
			ctx = context.WithValue(ctx, ctxTokenKey, raw)
			ctx = domain.ContextWithTenant(ctx, sess.TenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserFromContext returns the authenticated user from context.
func UserFromContext(ctx context.Context) (*domain.User, bool) {
	u, ok := ctx.Value(ctxUserKey).(*domain.User)
	return u, ok && u != nil
}

// SessionFromContext returns the active auth session from context.
func SessionFromContext(ctx context.Context) (*domain.AuthSession, bool) {
	s, ok := ctx.Value(ctxSessionKey).(*domain.AuthSession)
	return s, ok && s != nil
}

// TenantIDFromContext returns the verified tenant_id from the server-side session in context.
func TenantIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	sess, ok := SessionFromContext(ctx)
	if !ok || sess.TenantID == uuid.Nil {
		return uuid.Nil, false
	}
	return sess.TenantID, true
}

// RawTokenFromContext returns the raw bearer/cookie token associated with the current request.
func RawTokenFromContext(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(ctxTokenKey).(string)
	return t, ok && t != ""
}

func strPtr(v string) *string { return &v }

func strPtrIfNonEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
