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

// Login validates credentials and creates an expiring session backed by a SHA-256 token hash.
func (s *Service) Login(ctx context.Context, email, password, userAgent, ipAddr string) (string, *domain.AuthSession, *domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return "", nil, nil, domain.ErrUnauthorized
	}

	user, err := s.store.Auth().GetUserByEmail(ctx, email)
	if err != nil {
		return "", nil, nil, domain.ErrUnauthorized
	}
	if err := VerifyPassword(user.PasswordHash, password); err != nil {
		return "", nil, nil, domain.ErrUnauthorized
	}

	rawToken, tokenHash, err := GenerateSessionToken()
	if err != nil {
		return "", nil, nil, err
	}
	now := s.nowFn().UTC()
	sess := &domain.AuthSession{
		ID:        uuid.New(),
		UserID:    user.ID,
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
