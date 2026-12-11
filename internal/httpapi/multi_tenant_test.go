package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/preparation/resume"
	"github.com/devansh/internpilot/internal/storage"
	"github.com/google/uuid"
)

// --- memStore implementations of AuthStore extensions, TenantStore, and OnboardingStore ---

func (m *memStore) UpdateUser(_ context.Context, u *domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *u
	m.users[u.ID] = &cp
	m.usersByEmail[u.Email] = &cp
	return nil
}

func (m *memStore) SoftDeleteUser(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	u.DeletedAt = &now
	return nil
}

func (m *memStore) RevokeAllUserSessions(_ context.Context, userID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for _, s := range m.sessions {
		if s.UserID == userID && s.RevokedAt == nil {
			s.RevokedAt = &now
		}
	}
	return nil
}

func (m *memStore) CreateTenant(_ context.Context, t *domain.Tenant) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *t
	m.tenants[t.ID] = &cp
	return nil
}

func (m *memStore) GetTenant(_ context.Context, tenantID uuid.UUID) (*domain.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tenants[tenantID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (m *memStore) CreateMembership(_ context.Context, mem *domain.TenantMembership) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *mem
	m.memberships[mem.UserID] = &cp
	return nil
}

func (m *memStore) GetUserPrimaryTenant(_ context.Context, userID uuid.UUID) (*domain.Tenant, *domain.TenantMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.memberships[userID]
	if !ok {
		return nil, nil, domain.ErrNotFound
	}
	t, ok := m.tenants[mem.TenantID]
	if !ok {
		return nil, nil, domain.ErrNotFound
	}
	cpT := *t
	cpM := *mem
	return &cpT, &cpM, nil
}

func (m *memStore) CreateEmailVerificationToken(_ context.Context, tok *domain.VerificationToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *tok
	m.verifyTokens[tok.TokenHash] = &cp
	return nil
}

func (m *memStore) ConsumeEmailVerificationToken(_ context.Context, tokenHash string) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok, ok := m.verifyTokens[tokenHash]
	if !ok || tok.UsedAt != nil || !tok.ExpiresAt.After(time.Now().UTC()) {
		return nil, domain.ErrNotFound
	}
	now := time.Now().UTC()
	tok.UsedAt = &now
	u, ok := m.users[tok.UserID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.EmailVerifiedAt = &now
	cp := *u
	return &cp, nil
}

func (m *memStore) CreatePasswordResetToken(_ context.Context, tok *domain.VerificationToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *tok
	m.resetTokens[tok.TokenHash] = &cp
	return nil
}

func (m *memStore) ConsumePasswordResetToken(_ context.Context, tokenHash, newHash string) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok, ok := m.resetTokens[tokenHash]
	if !ok || tok.UsedAt != nil || !tok.ExpiresAt.After(time.Now().UTC()) {
		return nil, domain.ErrNotFound
	}
	now := time.Now().UTC()
	tok.UsedAt = &now
	u, ok := m.users[tok.UserID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.PasswordHash = newHash
	for _, s := range m.sessions {
		if s.UserID == u.ID && s.RevokedAt == nil {
			s.RevokedAt = &now
		}
	}
	cp := *u
	return &cp, nil
}

func (m *memStore) ExportTenantData(_ context.Context, tenantID, userID uuid.UUID) (*domain.AccountExport, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, nil, domain.ErrNotFound
	}
	t, ok := m.tenants[tenantID]
	if !ok {
		return nil, nil, domain.ErrNotFound
	}
	exp := &domain.AccountExport{
		ExportedAt:   time.Now().UTC(),
		User:         *u,
		Tenant:       *t,
		Profile:      m.profiles[tenantID],
		Skills:       []domain.CandidateSkill{},
		Projects:     []domain.CandidateProject{},
		Education:    []domain.CandidateEducation{},
		Experience:   []domain.CandidateExperience{},
		Resumes:      []domain.ResumeVersion{},
		Applications: []domain.Application{},
	}
	for _, sk := range m.skills {
		if sk.TenantID == tenantID {
			exp.Skills = append(exp.Skills, *sk)
		}
	}
	return exp, nil, nil
}

func (m *memStore) DeleteTenantAndUser(_ context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []string
	for id, d := range m.resumeDocs {
		if d.TenantID == tenantID {
			keys = append(keys, d.ObjectKey)
			delete(m.resumeDocs, id)
		}
	}
	delete(m.profiles, tenantID)
	delete(m.tenants, tenantID)
	delete(m.memberships, userID)
	if u, ok := m.users[userID]; ok {
		delete(m.usersByEmail, u.Email)
		delete(m.users, userID)
	}
	now := time.Now().UTC()
	for _, s := range m.sessions {
		if s.UserID == userID {
			s.RevokedAt = &now
		}
	}
	return keys, nil
}

func (m *memStore) CreateResumeDocument(_ context.Context, doc *domain.ResumeDocument) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *doc
	m.resumeDocs[doc.ID] = &cp
	return nil
}

func (m *memStore) GetResumeDocument(_ context.Context, tenantID, docID uuid.UUID) (*domain.ResumeDocument, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.resumeDocs[docID]
	if !ok || d.TenantID != tenantID {
		return nil, domain.ErrNotFound
	}
	cp := *d
	return &cp, nil
}

func (m *memStore) UpdateResumeDocumentStatus(_ context.Context, tenantID, docID uuid.UUID, status domain.ParsingStatus, parsingErr *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.resumeDocs[docID]
	if !ok || d.TenantID != tenantID {
		return domain.ErrNotFound
	}
	d.ParsingStatus = status
	d.ParsingError = parsingErr
	return nil
}

func (m *memStore) ListResumeDocuments(_ context.Context, tenantID, candidateID uuid.UUID) ([]domain.ResumeDocument, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.ResumeDocument
	for _, d := range m.resumeDocs {
		if d.TenantID == tenantID && d.CandidateID == candidateID {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (m *memStore) CreateResumeExtraction(_ context.Context, ext *domain.ResumeExtraction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *ext
	m.extractions[ext.ID] = &cp
	return nil
}

func (m *memStore) GetLatestResumeExtraction(_ context.Context, tenantID, docID uuid.UUID) (*domain.ResumeExtraction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.extractions {
		if e.TenantID == tenantID && e.ResumeDocumentID == docID {
			cp := *e
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *memStore) GetLatestCandidateExtraction(_ context.Context, tenantID, candidateID uuid.UUID) (*domain.ResumeExtraction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.extractions {
		if e.TenantID == tenantID {
			if d, ok := m.resumeDocs[e.ResumeDocumentID]; ok && d.CandidateID == candidateID {
				cp := *e
				return &cp, nil
			}
		}
	}
	return nil, domain.ErrNotFound
}

func (m *memStore) ConfirmResumeExtraction(_ context.Context, tenantID, extID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.extractions[extID]
	if !ok || e.TenantID != tenantID {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	e.Status = domain.ExtractionConfirmed
	e.ConfirmedAt = &now
	return nil
}

func (m *memStore) ListSkills(_ context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateSkill, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.CandidateSkill
	for _, sk := range m.skills {
		if sk.TenantID == tenantID && sk.CandidateID == candidateID {
			if status != nil && sk.VerificationStatus != *status {
				continue
			}
			out = append(out, *sk)
		}
	}
	return out, nil
}

func (m *memStore) UpsertSkill(_ context.Context, skill *domain.CandidateSkill) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *skill
	m.skills[skill.ID] = &cp
	return nil
}

func (m *memStore) UpdateSkillStatus(_ context.Context, tenantID, candidateID, skillID uuid.UUID, status domain.SkillVerificationStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	sk, ok := m.skills[skillID]
	if !ok || sk.TenantID != tenantID || sk.CandidateID != candidateID {
		return domain.ErrNotFound
	}
	sk.VerificationStatus = status
	return nil
}

func (m *memStore) DeleteSkill(_ context.Context, tenantID, candidateID, skillID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	sk, ok := m.skills[skillID]
	if !ok || sk.TenantID != tenantID || sk.CandidateID != candidateID {
		return domain.ErrNotFound
	}
	delete(m.skills, skillID)
	return nil
}

func (m *memStore) ListProjects(_ context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateProject, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.CandidateProject
	for _, p := range m.projects {
		if p.TenantID == tenantID && p.CandidateID == candidateID {
			if status != nil && p.VerificationStatus != *status {
				continue
			}
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m *memStore) CreateProject(_ context.Context, proj *domain.CandidateProject) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *proj
	m.projects[proj.ID] = &cp
	return nil
}

func (m *memStore) UpdateProjectStatus(_ context.Context, tenantID, candidateID, projID uuid.UUID, status domain.SkillVerificationStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[projID]
	if !ok || p.TenantID != tenantID || p.CandidateID != candidateID {
		return domain.ErrNotFound
	}
	p.VerificationStatus = status
	return nil
}

func (m *memStore) ListEducation(_ context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateEducation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.CandidateEducation
	for _, e := range m.educations {
		if e.TenantID == tenantID && e.CandidateID == candidateID {
			if status != nil && e.VerificationStatus != *status {
				continue
			}
			out = append(out, *e)
		}
	}
	return out, nil
}

func (m *memStore) CreateEducation(_ context.Context, edu *domain.CandidateEducation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *edu
	m.educations[edu.ID] = &cp
	return nil
}

func (m *memStore) UpdateEducationStatus(_ context.Context, tenantID, candidateID, eduID uuid.UUID, status domain.SkillVerificationStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.educations[eduID]
	if !ok || e.TenantID != tenantID || e.CandidateID != candidateID {
		return domain.ErrNotFound
	}
	e.VerificationStatus = status
	return nil
}

func (m *memStore) ListExperience(_ context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateExperience, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.CandidateExperience
	for _, ex := range m.experiences {
		if ex.TenantID == tenantID && ex.CandidateID == candidateID {
			if status != nil && ex.VerificationStatus != *status {
				continue
			}
			out = append(out, *ex)
		}
	}
	return out, nil
}

func (m *memStore) CreateExperience(_ context.Context, exp *domain.CandidateExperience) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *exp
	m.experiences[exp.ID] = &cp
	return nil
}

func (m *memStore) UpdateExperienceStatus(_ context.Context, tenantID, candidateID, expID uuid.UUID, status domain.SkillVerificationStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.experiences[expID]
	if !ok || ex.TenantID != tenantID || ex.CandidateID != candidateID {
		return domain.ErrNotFound
	}
	ex.VerificationStatus = status
	return nil
}

// --- Multi-Tenant SaaS End-to-End & Isolation Tests ---

func TestMultiTenantRegistrationIsolationAndOnboarding(t *testing.T) {
	st := newMemStore()
	enq := &stubEnqueuer{}
	resumeDir := filepath.Join(t.TempDir(), "resumes")
	cfg := config.Config{
		AppEnv:              "test",
		RequestTimeout:      10 * time.Second,
		AuthSessionTTL:      time.Hour,
		AuthLoginRatePerMin: 60,
		APIRatePerMin:       600,
		ResumeStorageDir:    resumeDir,
		MaxResumeSizeBytes:  1024 * 1024,
		CORSOrigins:         []string{"http://localhost:5173"},
	}
	authSvc := auth.NewService(st, cfg.AuthSessionTTL, false)
	appSvc := application.NewService(st, enq)
	objStore, err := storage.NewLocalObjectStorage(resumeDir, "test-secret")
	if err != nil {
		t.Fatalf("local object storage: %v", err)
	}
	router := NewRouter(RouterDeps{
		Config:          cfg,
		Logger:          platform.NewLoggerWithWriter(io.Discard, "info", "test"),
		Store:           st,
		AuthService:     authSvc,
		AppService:      appSvc,
		Enqueuer:        enq,
		BrowserExecutor: stubBrowser{},
		ObjectStorage:   objStore,
		RedisPing:       func(context.Context) error { return nil },
		LoginLimiter:    auth.NewRateLimiter(60, 100),
		APILimiter:      auth.NewRateLimiter(600, 100),
	})

	doJSON := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. Register User A and verify email
	recRegA := doJSON(http.MethodPost, "/api/v1/auth/register", "", `{"email":"alice@example.edu","password":"alice-password-1","full_name":"Alice"}`)
	if recRegA.Code != http.StatusCreated {
		t.Fatalf("register A failed: %d %s", recRegA.Code, recRegA.Body.String())
	}
	var regA struct {
		Token             string        `json:"token"`
		Tenant            domain.Tenant `json:"tenant"`
		VerificationToken string        `json:"verification_token"`
	}
	_ = json.Unmarshal(recRegA.Body.Bytes(), &regA)

	recVerify := doJSON(http.MethodPost, "/api/v1/auth/verify-email", "", `{"token":"`+regA.VerificationToken+`"}`)
	if recVerify.Code != http.StatusOK {
		t.Fatalf("verify email failed: %d %s", recVerify.Code, recVerify.Body.String())
	}

	// 2. Register User B
	recRegB := doJSON(http.MethodPost, "/api/v1/auth/register", "", `{"email":"bob@example.edu","password":"bob-password-1","full_name":"Bob"}`)
	if recRegB.Code != http.StatusCreated {
		t.Fatalf("register B failed: %d %s", recRegB.Code, recRegB.Body.String())
	}
	var regB struct {
		Token  string        `json:"token"`
		Tenant domain.Tenant `json:"tenant"`
	}
	_ = json.Unmarshal(recRegB.Body.Bytes(), &regB)
	if regA.Tenant.ID == regB.Tenant.ID {
		t.Fatalf("expected distinct personal tenants for User A and User B")
	}

	// 3. User A uploads a PDF resume via /api/v1/resumes/upload
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "alice.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4\n(Golang PostgreSQL Docker) Tj"))
	_ = mw.Close()

	reqUp := httptest.NewRequest(http.MethodPost, "/api/v1/resumes/upload", &mpBuf)
	reqUp.Header.Set("Authorization", "Bearer "+regA.Token)
	reqUp.Header.Set("Content-Type", mw.FormDataContentType())
	recUp := httptest.NewRecorder()
	router.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusAccepted {
		t.Fatalf("resume upload failed: %d %s", recUp.Code, recUp.Body.String())
	}
	var upResp struct {
		ResumeDocument domain.ResumeDocument `json:"resume_document"`
	}
	_ = json.Unmarshal(recUp.Body.Bytes(), &upResp)

	// 4. Simulate worker executing resume:extract for User A
	profA := st.profiles[regA.Tenant.ID]
	if err := resume.ExtractAndPersistOnboarding(context.Background(), st, objStore, nil, regA.Tenant.ID, profA.ID, upResp.ResumeDocument.ID); err != nil {
		t.Fatalf("ExtractAndPersistOnboarding: %v", err)
	}

	// 5. Verify User A sees extracted skills in PENDING_CONFIRMATION, while User B sees nothing (and cannot read User A's resume status even if spoofing X-Tenant-ID)
	recExtA := doJSON(http.MethodGet, "/api/v1/profile/extracted", regA.Token, "")
	if recExtA.Code != http.StatusOK || !strings.Contains(recExtA.Body.String(), "PENDING_CONFIRMATION") {
		t.Fatalf("expected PENDING_CONFIRMATION extracted items for User A, got %d %s", recExtA.Code, recExtA.Body.String())
	}

	reqCross := httptest.NewRequest(http.MethodGet, "/api/v1/resumes/"+upResp.ResumeDocument.ID.String()+"/status", nil)
	reqCross.Header.Set("Authorization", "Bearer "+regB.Token)
	reqCross.Header.Set("X-Tenant-ID", regA.Tenant.ID.String()) // Attempted tenant spoofing!
	recCross := httptest.NewRecorder()
	router.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusNotFound && recCross.Code != http.StatusForbidden {
		t.Fatalf("expected 404/403 on cross-tenant resume status access, got %d", recCross.Code)
	}

	// 6. User A confirms extracted profile
	var extResp struct {
		Extraction domain.ResumeExtraction `json:"extraction"`
		Skills     []domain.CandidateSkill `json:"skills"`
	}
	_ = json.Unmarshal(recExtA.Body.Bytes(), &extResp)
	if len(extResp.Skills) == 0 {
		t.Fatalf("expected at least 1 extracted skill")
	}
	confirmBody, _ := json.Marshal(confirmProfileRequest{
		ExtractionID:       &extResp.Extraction.ID,
		ConfirmSkillIDs:    []uuid.UUID{extResp.Skills[0].ID},
		MarkProfileConfirm: true,
	})
	recConf := doJSON(http.MethodPost, "/api/v1/profile/confirm", regA.Token, string(confirmBody))
	if recConf.Code != http.StatusOK || !strings.Contains(recConf.Body.String(), "CONFIRMED") {
		t.Fatalf("confirm profile failed: %d %s", recConf.Code, recConf.Body.String())
	}

	// 7. Account export & password reset & delete
	recExport := doJSON(http.MethodGet, "/api/v1/account/export", regA.Token, "")
	if recExport.Code != http.StatusOK || !strings.Contains(recExport.Body.String(), "alice@example.edu") {
		t.Fatalf("account export failed: %d %s", recExport.Code, recExport.Body.String())
	}

	recForgot := doJSON(http.MethodPost, "/api/v1/auth/forgot-password", "", `{"email":"bob@example.edu"}`)
	if recForgot.Code != http.StatusOK {
		t.Fatalf("forgot-password failed: %d", recForgot.Code)
	}
	var forgotResp struct {
		ResetToken string `json:"reset_token"`
	}
	_ = json.Unmarshal(recForgot.Body.Bytes(), &forgotResp)
	recReset := doJSON(http.MethodPost, "/api/v1/auth/reset-password", "", `{"token":"`+forgotResp.ResetToken+`","new_password":"bob-new-password-2"}`)
	if recReset.Code != http.StatusOK {
		t.Fatalf("reset-password failed: %d %s", recReset.Code, recReset.Body.String())
	}
	// Old Bob session must be revoked after password reset
	recOldBob := doJSON(http.MethodGet, "/api/v1/account", regB.Token, "")
	if recOldBob.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after password reset revokes sessions, got %d", recOldBob.Code)
	}

	// Delete User A account and verify object storage cleanup
	recDel := doJSON(http.MethodDelete, "/api/v1/account", regA.Token, "")
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete account failed: %d %s", recDel.Code, recDel.Body.String())
	}
	if _, err := objStore.GetObject(context.Background(), upResp.ResumeDocument.ObjectKey); err == nil {
		t.Fatalf("expected User A resume object to be deleted on account deletion")
	}
}
