package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type mockAuthStore struct {
	mu       sync.Mutex
	users    map[uuid.UUID]*domain.User
	byEmail  map[string]*domain.User
	sessions map[string]*domain.AuthSession
	audits   []domain.AuditLog
}

func newMockAuthStore() *mockAuthStore {
	return &mockAuthStore{
		users:    make(map[uuid.UUID]*domain.User),
		byEmail:  make(map[string]*domain.User),
		sessions: make(map[string]*domain.AuthSession),
	}
}

type mockStoreWrapper struct {
	auth *mockAuthStore
}

func (m *mockStoreWrapper) WithTx(ctx context.Context, fn func(domain.Store) error) error {
	return fn(m)
}
func (m *mockStoreWrapper) Ping(context.Context) error            { return nil }
func (m *mockStoreWrapper) Auth() domain.AuthStore                { return m.auth }
func (m *mockStoreWrapper) Tenants() domain.TenantStore           { return nil }
func (m *mockStoreWrapper) Onboarding() domain.OnboardingStore    { return nil }
func (m *mockStoreWrapper) Candidates() domain.CandidateStore     { return nil }
func (m *mockStoreWrapper) Resumes() domain.ResumeStore           { return nil }
func (m *mockStoreWrapper) Companies() domain.CompanyStore        { return nil }
func (m *mockStoreWrapper) Jobs() domain.JobStore                 { return nil }
func (m *mockStoreWrapper) Assessments() domain.AssessmentStore   { return nil }
func (m *mockStoreWrapper) Applications() domain.ApplicationStore { return nil }
func (m *mockStoreWrapper) BrowserTasks() domain.BrowserTaskStore { return nil }
func (m *mockStoreWrapper) Audit() domain.AuditStore              { return m.auth }

func (a *mockAuthStore) GetUserByEmail(_ context.Context, email string) (*domain.User, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, ok := a.byEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (a *mockAuthStore) GetUserByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, ok := a.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (a *mockAuthStore) CreateUser(_ context.Context, user *domain.User) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cp := *user
	a.users[user.ID] = &cp
	a.byEmail[user.Email] = &cp
	return nil
}
func (a *mockAuthStore) UpdateUser(_ context.Context, user *domain.User) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cp := *user
	a.users[user.ID] = &cp
	a.byEmail[user.Email] = &cp
	return nil
}
func (a *mockAuthStore) SoftDeleteUser(_ context.Context, id uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, ok := a.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	u.DeletedAt = &now
	return nil
}
func (a *mockAuthStore) RevokeAllUserSessions(_ context.Context, userID uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().UTC()
	for _, s := range a.sessions {
		if s.UserID == userID && s.RevokedAt == nil {
			s.RevokedAt = &now
		}
	}
	return nil
}
func (a *mockAuthStore) CreateSession(_ context.Context, sess *domain.AuthSession) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cp := *sess
	a.sessions[sess.TokenHash] = &cp
	return nil
}
func (a *mockAuthStore) GetSessionByTokenHash(_ context.Context, tokenHash string) (*domain.AuthSession, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[tokenHash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *s
	return &cp, nil
}
func (a *mockAuthStore) RevokeSession(_ context.Context, tokenHash string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[tokenHash]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	s.RevokedAt = &now
	return nil
}
func (a *mockAuthStore) Record(_ context.Context, entry *domain.AuditLog) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.audits = append(a.audits, *entry)
	return nil
}
func (a *mockAuthStore) ListRecent(_ context.Context, limit int) ([]domain.AuditLog, error) {
	return a.audits, nil
}

func TestEnsureBootstrapUserLoginLogoutAndMiddleware(t *testing.T) {
	ms := newMockAuthStore()
	store := &mockStoreWrapper{auth: ms}
	svc := NewService(store, time.Hour, false)

	ctx := context.Background()
	u, err := svc.EnsureBootstrapUser(ctx, "Owner@Example.com", "strong-password-123")
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if u.Email != "owner@example.com" {
		t.Fatalf("expected lowercased email, got %s", u.Email)
	}
	cost, err := bcrypt.Cost([]byte(u.PasswordHash))
	if err != nil || cost < 12 {
		t.Fatalf("expected bcrypt cost >= 12, got %d (err=%v)", cost, err)
	}

	// Idempotent second call
	u2, err := svc.EnsureBootstrapUser(ctx, "owner@example.com", "strong-password-123")
	if err != nil || u2.ID != u.ID {
		t.Fatalf("expected idempotent bootstrap user")
	}

	// Wrong password rejected
	if _, _, _, err := svc.Login(ctx, "owner@example.com", "wrong-pass", "ua", "127.0.0.1"); err == nil {
		t.Fatal("expected error for wrong password")
	}

	// Successful login stores only SHA-256 hash, not raw token
	rawToken, sess, loggedUser, err := svc.Login(ctx, "owner@example.com", "strong-password-123", "ua", "127.0.0.1")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if loggedUser.ID != u.ID || sess.TokenHash == rawToken || sess.TokenHash != HashToken(rawToken) {
		t.Fatalf("session token hash invariant violated")
	}

	// Middleware accepts Bearer and Cookie
	protected := RequireAuth(svc, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxUser, ok := UserFromContext(r.Context())
		if !ok || ctxUser.ID != u.ID {
			t.Fatalf("expected user in context")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with bearer, got %d", rec.Code)
	}

	reqCookie := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	reqCookie.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rawToken})
	recCookie := httptest.NewRecorder()
	protected.ServeHTTP(recCookie, reqCookie)
	if recCookie.Code != http.StatusOK {
		t.Fatalf("expected 200 with cookie, got %d", recCookie.Code)
	}

	// Logout revokes token
	if err := svc.Logout(ctx, rawToken); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	recRevoked := httptest.NewRecorder()
	protected.ServeHTTP(recRevoked, req)
	if recRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", recRevoked.Code)
	}
}

func TestRateLimiterBlocksOverQuota(t *testing.T) {
	rl := NewRateLimiter(60, 2)
	mw := rl.Middleware(ClientIP, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
	}

	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req3.RemoteAddr = "192.0.2.10:1234"
	rec3 := httptest.NewRecorder()
	mw.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd burst request, got %d", rec3.Code)
	}
}
