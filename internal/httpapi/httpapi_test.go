package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/storage"
	"github.com/google/uuid"
)

type memStore struct {
	mu           sync.Mutex
	pingErr      error
	users        map[uuid.UUID]*domain.User
	usersByEmail map[string]*domain.User
	sessions     map[string]*domain.AuthSession
	tenants      map[uuid.UUID]*domain.Tenant
	memberships  map[uuid.UUID]*domain.TenantMembership
	verifyTokens map[string]*domain.VerificationToken
	resetTokens  map[string]*domain.VerificationToken
	profiles     map[uuid.UUID]*domain.CandidateProfile
	prefsByCand  map[uuid.UUID]*domain.Preferences
	profile      *domain.CandidateProfile
	prefs        *domain.Preferences
	resumeDocs   map[uuid.UUID]*domain.ResumeDocument
	extractions  map[uuid.UUID]*domain.ResumeExtraction
	skills       map[uuid.UUID]*domain.CandidateSkill
	projects     map[uuid.UUID]*domain.CandidateProject
	educations   map[uuid.UUID]*domain.CandidateEducation
	experiences  map[uuid.UUID]*domain.CandidateExperience
	facts        map[uuid.UUID]*domain.CandidateFact
	resumes      map[uuid.UUID]*domain.ResumeVersion
	companies    map[uuid.UUID]*domain.Company
	jobs         map[uuid.UUID]*domain.JobWithAssessment
	assessments  map[uuid.UUID]*domain.JobAssessment
	apps         map[uuid.UUID]*domain.Application
	answers      map[uuid.UUID][]domain.ApplicationAnswer
	events       map[uuid.UUID][]domain.ApplicationEvent
	authz        map[uuid.UUID]*domain.SubmissionAuthorization
	browserTasks map[uuid.UUID]*domain.BrowserTask
	audits       []domain.AuditLog
	appStats     domain.ApplicationStats
}

func newMemStore() *memStore {
	return &memStore{
		users:        make(map[uuid.UUID]*domain.User),
		usersByEmail: make(map[string]*domain.User),
		sessions:     make(map[string]*domain.AuthSession),
		tenants:      make(map[uuid.UUID]*domain.Tenant),
		memberships:  make(map[uuid.UUID]*domain.TenantMembership),
		verifyTokens: make(map[string]*domain.VerificationToken),
		resetTokens:  make(map[string]*domain.VerificationToken),
		profiles:     make(map[uuid.UUID]*domain.CandidateProfile),
		prefsByCand:  make(map[uuid.UUID]*domain.Preferences),
		resumeDocs:   make(map[uuid.UUID]*domain.ResumeDocument),
		extractions:  make(map[uuid.UUID]*domain.ResumeExtraction),
		skills:       make(map[uuid.UUID]*domain.CandidateSkill),
		projects:     make(map[uuid.UUID]*domain.CandidateProject),
		educations:   make(map[uuid.UUID]*domain.CandidateEducation),
		experiences:  make(map[uuid.UUID]*domain.CandidateExperience),
		facts:        make(map[uuid.UUID]*domain.CandidateFact),
		resumes:      make(map[uuid.UUID]*domain.ResumeVersion),
		companies:    make(map[uuid.UUID]*domain.Company),
		jobs:         make(map[uuid.UUID]*domain.JobWithAssessment),
		assessments:  make(map[uuid.UUID]*domain.JobAssessment),
		apps:         make(map[uuid.UUID]*domain.Application),
		answers:      make(map[uuid.UUID][]domain.ApplicationAnswer),
		events:       make(map[uuid.UUID][]domain.ApplicationEvent),
		authz:        make(map[uuid.UUID]*domain.SubmissionAuthorization),
		browserTasks: make(map[uuid.UUID]*domain.BrowserTask),
	}
}

func (m *memStore) WithTx(_ context.Context, fn func(domain.Store) error) error { return fn(m) }
func (m *memStore) Ping(context.Context) error                                  { return m.pingErr }
func (m *memStore) Auth() domain.AuthStore                                      { return m }
func (m *memStore) Tenants() domain.TenantStore                                 { return m }
func (m *memStore) Onboarding() domain.OnboardingStore                          { return m }
func (m *memStore) Candidates() domain.CandidateStore                           { return m }
func (m *memStore) Resumes() domain.ResumeStore                                 { return m }
func (m *memStore) Companies() domain.CompanyStore                              { return m }
func (m *memStore) Jobs() domain.JobStore                                       { return m }
func (m *memStore) Assessments() domain.AssessmentStore                         { return m }
func (m *memStore) Applications() domain.ApplicationStore                       { return m }
func (m *memStore) BrowserTasks() domain.BrowserTaskStore                       { return m }
func (m *memStore) Audit() domain.AuditStore                                    { return m }

func (m *memStore) GetUserByEmail(_ context.Context, email string) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (m *memStore) GetUserByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (m *memStore) CreateUser(_ context.Context, u *domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *u
	m.users[u.ID] = &cp
	m.usersByEmail[u.Email] = &cp
	return nil
}
func (m *memStore) CreateSession(_ context.Context, s *domain.AuthSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *s
	m.sessions[s.TokenHash] = &cp
	return nil
}
func (m *memStore) GetSessionByTokenHash(_ context.Context, h string) (*domain.AuthSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[h]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *s
	return &cp, nil
}
func (m *memStore) RevokeSession(_ context.Context, h string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[h]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	s.RevokedAt = &now
	return nil
}

func (m *memStore) GetPrimaryProfile(ctx context.Context) (*domain.CandidateProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if tid, ok := domain.TenantFromContext(ctx); ok {
		if p, exists := m.profiles[tid]; exists {
			cp := *p
			return &cp, nil
		}
		return nil, domain.ErrNotFound
	}
	if m.profile == nil {
		return nil, domain.ErrNotFound
	}
	cp := *m.profile
	return &cp, nil
}
func (m *memStore) UpsertProfile(ctx context.Context, p *domain.CandidateProfile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.TenantID == uuid.Nil {
		if tid, ok := domain.TenantFromContext(ctx); ok {
			p.TenantID = tid
		}
	}
	cp := *p
	if cp.TenantID != uuid.Nil {
		m.profiles[cp.TenantID] = &cp
	}
	m.profile = &cp
	return nil
}
func (m *memStore) GetPreferences(_ context.Context, candID uuid.UUID) (*domain.Preferences, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.prefsByCand[candID]; ok {
		cp := *p
		return &cp, nil
	}
	if m.prefs == nil {
		return nil, domain.ErrNotFound
	}
	cp := *m.prefs
	return &cp, nil
}
func (m *memStore) UpsertPreferences(_ context.Context, p *domain.Preferences) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	cp := *p
	m.prefsByCand[cp.CandidateID] = &cp
	m.prefs = &cp
	return nil
}
func (m *memStore) ListFacts(_ context.Context, _ uuid.UUID, cat *domain.FactCategory, st *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.CandidateFact
	for _, f := range m.facts {
		if cat != nil && f.Category != *cat {
			continue
		}
		if st != nil && f.VerificationStatus != *st {
			continue
		}
		out = append(out, *f)
	}
	return out, nil
}
func (m *memStore) CreateFact(_ context.Context, f *domain.CandidateFact) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *f
	m.facts[f.ID] = &cp
	return nil
}
func (m *memStore) UpdateFact(_ context.Context, f *domain.CandidateFact) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.facts[f.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *f
	m.facts[f.ID] = &cp
	return nil
}
func (m *memStore) DeleteFact(_ context.Context, _ uuid.UUID, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.facts[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.facts, id)
	return nil
}

func (m *memStore) ListResumes(context.Context, uuid.UUID) ([]domain.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.ResumeVersion
	for _, r := range m.resumes {
		if !r.IsArchived {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (m *memStore) GetResume(_ context.Context, id uuid.UUID) (*domain.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.resumes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *r
	return &cp, nil
}
func (m *memStore) CreateResume(_ context.Context, r *domain.ResumeVersion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *r
	m.resumes[r.ID] = &cp
	return nil
}
func (m *memStore) UpdateResume(_ context.Context, r *domain.ResumeVersion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *r
	m.resumes[r.ID] = &cp
	return nil
}
func (m *memStore) SetDefaultResume(_ context.Context, candID, resumeID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.resumes {
		if r.CandidateID == candID {
			r.IsDefault = r.ID == resumeID
		}
	}
	return nil
}
func (m *memStore) ArchiveResume(_ context.Context, _ uuid.UUID, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.resumes[id]
	if !ok {
		return domain.ErrNotFound
	}
	r.IsArchived = true
	return nil
}

func (m *memStore) ListCompanies(context.Context) ([]domain.Company, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Company
	for _, c := range m.companies {
		out = append(out, *c)
	}
	return out, nil
}
func (m *memStore) ListEnabledDueForScan(context.Context) ([]domain.Company, error) {
	return m.ListCompanies(context.Background())
}
func (m *memStore) GetCompany(_ context.Context, id uuid.UUID) (*domain.Company, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.companies[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}
func (m *memStore) CreateCompany(_ context.Context, c *domain.Company) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *c
	m.companies[c.ID] = &cp
	return nil
}
func (m *memStore) UpdateCompany(_ context.Context, c *domain.Company) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *c
	m.companies[c.ID] = &cp
	return nil
}
func (m *memStore) DeleteCompany(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.companies[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.companies, id)
	return nil
}
func (m *memStore) RecordScanResult(context.Context, uuid.UUID, *string) error { return nil }

func (m *memStore) UpsertJobFromSource(context.Context, *domain.JobSource, *domain.Job) (*domain.Job, bool, error) {
	return nil, false, nil
}
func (m *memStore) ListJobs(_ context.Context, _ *uuid.UUID, filter domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.JobWithAssessment
	for _, j := range m.jobs {
		if filter.Eligibility != nil && (j.Assessment == nil || j.Assessment.EligibilityOutcome != *filter.Eligibility) {
			continue
		}
		if filter.MinScore != nil && (j.Assessment == nil || j.Assessment.MatchScore < *filter.MinScore) {
			continue
		}
		out = append(out, *j)
	}
	return out, len(out), nil
}
func (m *memStore) GetJob(_ context.Context, _ *uuid.UUID, id uuid.UUID) (*domain.JobWithAssessment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *j
	return &cp, nil
}
func (m *memStore) GetJobStats(context.Context, *uuid.UUID) (*domain.JobStats, error) {
	return &domain.JobStats{Total: len(m.jobs)}, nil
}
func (m *memStore) MarkRemovedMissingSources(context.Context, uuid.UUID, string, []string) (int, error) {
	return 0, nil
}

func (m *memStore) GetCurrentAssessment(_ context.Context, jobID, _ uuid.UUID) (*domain.JobAssessment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assessments[jobID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (m *memStore) GetByInputHash(context.Context, uuid.UUID, uuid.UUID, string) (*domain.JobAssessment, error) {
	return nil, domain.ErrNotFound
}
func (m *memStore) SaveAssessment(context.Context, *domain.JobAssessment) error { return nil }

func (m *memStore) ListApplications(_ context.Context, _ uuid.UUID, filter domain.ApplicationFilter) ([]domain.Application, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Application
	for _, a := range m.apps {
		if filter.Status != nil && a.Status != *filter.Status {
			continue
		}
		out = append(out, *a)
	}
	return out, len(out), nil
}
func (m *memStore) GetApplication(_ context.Context, id uuid.UUID) (*domain.Application, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (m *memStore) GetApplicationByJobCandidate(context.Context, uuid.UUID, uuid.UUID) (*domain.Application, error) {
	return nil, domain.ErrNotFound
}
func (m *memStore) CreateApplication(_ context.Context, a *domain.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *a
	m.apps[a.ID] = &cp
	return nil
}
func (m *memStore) UpdateApplication(_ context.Context, a *domain.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *a
	m.apps[a.ID] = &cp
	return nil
}
func (m *memStore) GetApplicationStats(context.Context, uuid.UUID) (*domain.ApplicationStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := m.appStats
	cp.Total = len(m.apps)
	return &cp, nil
}
func (m *memStore) ListAnswers(_ context.Context, appID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.ApplicationAnswer(nil), m.answers[appID]...), nil
}
func (m *memStore) ListBankAnswers(context.Context, uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}
func (m *memStore) UpsertAnswer(_ context.Context, ans *domain.ApplicationAnswer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ans.ApplicationID == nil {
		return nil
	}
	list := m.answers[*ans.ApplicationID]
	for i := range list {
		if list[i].QuestionKey == ans.QuestionKey {
			list[i] = *ans
			m.answers[*ans.ApplicationID] = list
			return nil
		}
	}
	m.answers[*ans.ApplicationID] = append(list, *ans)
	return nil
}
func (m *memStore) AppendEvent(_ context.Context, ev *domain.ApplicationEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events[ev.ApplicationID] = append(m.events[ev.ApplicationID], *ev)
	return nil
}
func (m *memStore) ListEvents(_ context.Context, appID uuid.UUID) ([]domain.ApplicationEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.ApplicationEvent(nil), m.events[appID]...), nil
}
func (m *memStore) CreateSubmissionAuthorization(_ context.Context, authz *domain.SubmissionAuthorization) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *authz
	m.authz[authz.ID] = &cp
	return nil
}
func (m *memStore) GetValidAuthorization(_ context.Context, appID uuid.UUID, h string) (*domain.SubmissionAuthorization, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.authz {
		if a.ApplicationID == appID && a.TokenHash == h {
			return a, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (m *memStore) MarkAuthorizationUsed(context.Context, uuid.UUID) error { return nil }
func (m *memStore) CreateTask(_ context.Context, bt *domain.BrowserTask) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *bt
	m.browserTasks[bt.ID] = &cp
	return nil
}
func (m *memStore) GetTask(_ context.Context, id uuid.UUID) (*domain.BrowserTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bt, ok := m.browserTasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *bt
	return &cp, nil
}
func (m *memStore) GetLatestForApplication(_ context.Context, appID uuid.UUID) (*domain.BrowserTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, bt := range m.browserTasks {
		if bt.ApplicationID == appID {
			cp := *bt
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (m *memStore) UpdateTaskResult(_ context.Context, bt *domain.BrowserTask) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *bt
	m.browserTasks[bt.ID] = &cp
	return nil
}
func (m *memStore) Record(_ context.Context, entry *domain.AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, *entry)
	return nil
}
func (m *memStore) ListRecent(context.Context, int) ([]domain.AuditLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.AuditLog(nil), m.audits...), nil
}

type stubEnqueuer struct {
	scanAllCount  int
	scanCompanies []uuid.UUID
	assessJobs    []uuid.UUID
	prepareJobs   []uuid.UUID
	browserExecs  []uuid.UUID
}

func (s *stubEnqueuer) EnqueueScanAll(context.Context, string, string) error {
	s.scanAllCount++
	return nil
}
func (s *stubEnqueuer) EnqueueScanCompany(_ context.Context, id uuid.UUID, _ bool, _ string) error {
	s.scanCompanies = append(s.scanCompanies, id)
	return nil
}
func (s *stubEnqueuer) EnqueueAssessJob(_ context.Context, jobID, _ uuid.UUID, _ bool) error {
	s.assessJobs = append(s.assessJobs, jobID)
	return nil
}
func (s *stubEnqueuer) EnqueuePrepareApplication(_ context.Context, jobID, _ uuid.UUID, _ bool) error {
	s.prepareJobs = append(s.prepareJobs, jobID)
	return nil
}
func (s *stubEnqueuer) EnqueueBrowserExecution(_ context.Context, taskID, _ uuid.UUID, _ string) error {
	s.browserExecs = append(s.browserExecs, taskID)
	return nil
}
func (s *stubEnqueuer) EnqueueApplicationVerify(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *stubEnqueuer) EnqueueResumeExtract(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

type stubBrowser struct{}

func (stubBrowser) Execute(context.Context, domain.BrowserTaskRequest) (*domain.BrowserTaskResult, error) {
	return nil, nil
}
func (stubBrowser) Health(context.Context) error { return nil }

func setupTestServer(t *testing.T) (http.Handler, *memStore, *stubEnqueuer, string) {
	t.Helper()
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
	if _, err := authSvc.EnsureBootstrapUser(context.Background(), "owner@internpilot.dev", "super-secret-pass"); err != nil {
		t.Fatalf("bootstrap user: %v", err)
	}
	appSvc := application.NewService(st, enq)
	logger := platform.NewLoggerWithWriter(io.Discard, "info", "test")
	objStore, err := storage.NewLocalObjectStorage(resumeDir, "test-secret")
	if err != nil {
		t.Fatalf("local object storage: %v", err)
	}

	router := NewRouter(RouterDeps{
		Config:          cfg,
		Logger:          logger,
		Store:           st,
		AuthService:     authSvc,
		AppService:      appSvc,
		Enqueuer:        enq,
		BrowserExecutor: stubBrowser{},
		ObjectStorage:   objStore,
		RedisPing:       func(context.Context) error { return nil },
		LoginLimiter:    auth.NewRateLimiter(60, 20),
		APILimiter:      auth.NewRateLimiter(600, 100),
	})

	// Login to get Bearer token
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"owner@internpilot.dev","password":"super-secret-pass"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return router, st, enq, loginResp.Token
}

func TestHealthzReadyzAndAuthGuards(t *testing.T) {
	router, st, _, token := setupTestServer(t)

	// /healthz public + X-Request-ID
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get(RequestIDHeader) == "" {
		t.Fatalf("expected 200 and X-Request-ID, got %d", rec.Code)
	}

	// /readyz 200 -> 503 when DB fails
	recReady := httptest.NewRecorder()
	router.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recReady.Code != http.StatusOK {
		t.Fatalf("expected 200 readyz, got %d", recReady.Code)
	}
	st.pingErr = errors.New("db down")
	recDown := httptest.NewRecorder()
	router.ServeHTTP(recDown, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 readyz when db down, got %d", recDown.Code)
	}
	st.pingErr = nil

	// Unauthenticated /api/v1/auth/me -> 401 error envelope
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recUnauth.Code)
	}
	var env ErrorEnvelope
	if err := json.Unmarshal(recUnauth.Body.Bytes(), &env); err != nil || env.Error.Code != "UNAUTHORIZED" || env.Error.RequestID == "" {
		t.Fatalf("unexpected error envelope: %s", recUnauth.Body.String())
	}

	// Authenticated /api/v1/auth/me -> 200
	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+token)
	recMe := httptest.NewRecorder()
	router.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK {
		t.Fatalf("expected 200 /auth/me, got %d", recMe.Code)
	}
}

func TestProfileSeedDefaultResumeUploadAndDownloadSecurity(t *testing.T) {
	router, st, _, token := setupTestServer(t)

	// Seed default profile -> min_stipend_monthly MUST remain null
	reqSeed := httptest.NewRequest(http.MethodPost, "/api/v1/profile/seed-default", nil)
	reqSeed.Header.Set("Authorization", "Bearer "+token)
	recSeed := httptest.NewRecorder()
	router.ServeHTTP(recSeed, reqSeed)
	if recSeed.Code != http.StatusCreated {
		t.Fatalf("expected 201 seed-default, got %d: %s", recSeed.Code, recSeed.Body.String())
	}
	if st.prefs == nil || st.prefs.MinStipendMonthly != nil {
		t.Fatalf("expected nullable nil min_stipend_monthly after seed-default")
	}

	// Upload non-PDF rejected
	var badBuf bytes.Buffer
	badWriter := multipart.NewWriter(&badBuf)
	fw, _ := badWriter.CreateFormFile("file", "notpdf.txt")
	_, _ = fw.Write([]byte("hello world"))
	_ = badWriter.Close()
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/resumes", &badBuf)
	reqBad.Header.Set("Authorization", "Bearer "+token)
	reqBad.Header.Set("Content-Type", badWriter.FormDataContentType())
	recBad := httptest.NewRecorder()
	router.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-PDF upload, got %d", recBad.Code)
	}

	// Upload valid %PDF- file
	var pdfBuf bytes.Buffer
	pdfWriter := multipart.NewWriter(&pdfBuf)
	_ = pdfWriter.WriteField("name", "Backend Resume")
	_ = pdfWriter.WriteField("specialization", "backend_engineering")
	_ = pdfWriter.WriteField("is_default", "true")
	pfw, _ := pdfWriter.CreateFormFile("file", "../../evil_resume.pdf")
	pdfContent := []byte("%PDF-1.4\n%test-pdf-payload\n%%EOF\n")
	_, _ = pfw.Write(pdfContent)
	_ = pdfWriter.Close()

	reqUpload := httptest.NewRequest(http.MethodPost, "/api/v1/resumes", &pdfBuf)
	reqUpload.Header.Set("Authorization", "Bearer "+token)
	reqUpload.Header.Set("Content-Type", pdfWriter.FormDataContentType())
	recUpload := httptest.NewRecorder()
	router.ServeHTTP(recUpload, reqUpload)
	if recUpload.Code != http.StatusCreated {
		t.Fatalf("expected 201 upload, got %d: %s", recUpload.Code, recUpload.Body.String())
	}
	if strings.Contains(recUpload.Body.String(), "storage_path") {
		t.Fatalf("API must never expose storage_path")
	}
	var uploaded domain.ResumeVersion
	if err := json.Unmarshal(recUpload.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("decode uploaded resume: %v", err)
	}
	if uploaded.FileName != "evil_resume.pdf" {
		t.Fatalf("expected sanitized filename evil_resume.pdf, got %s", uploaded.FileName)
	}

	// Verify file permissions 0600 on disk
	stored := st.resumes[uploaded.ID]
	info, err := os.Stat(stored.StoragePath)
	if err != nil {
		t.Fatalf("stat stored resume: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions on resume file, got %o", info.Mode().Perm())
	}

	// Download resume
	reqDL := httptest.NewRequest(http.MethodGet, "/api/v1/resumes/"+uploaded.ID.String()+"/download", nil)
	reqDL.Header.Set("Authorization", "Bearer "+token)
	recDL := httptest.NewRecorder()
	router.ServeHTTP(recDL, reqDL)
	if recDL.Code != http.StatusOK || !bytes.Equal(recDL.Body.Bytes(), pdfContent) {
		t.Fatalf("download failed: %d", recDL.Code)
	}
	if !strings.Contains(recDL.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected attachment Content-Disposition")
	}

	// Path traversal guard blocks tampered storage path outside RESUME_STORAGE_DIR
	stored.StoragePath = "/etc/passwd"
	recTrav := httptest.NewRecorder()
	router.ServeHTTP(recTrav, reqDL)
	if recTrav.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for path outside storage dir, got %d", recTrav.Code)
	}
}

func TestCompaniesJobsApplicationsAndControlPlane(t *testing.T) {
	router, st, enq, token := setupTestServer(t)

	// Seed profile
	reqSeed := httptest.NewRequest(http.MethodPost, "/api/v1/profile/seed-default", nil)
	reqSeed.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(httptest.NewRecorder(), reqSeed)

	// Create company + trigger scan
	reqComp := httptest.NewRequest(http.MethodPost, "/api/v1/companies", strings.NewReader(`{"name":"Acme Labs","ats_type":"greenhouse","board_identifier":"acmelabs"}`))
	reqComp.Header.Set("Authorization", "Bearer "+token)
	reqComp.Header.Set("Content-Type", "application/json")
	recComp := httptest.NewRecorder()
	router.ServeHTTP(recComp, reqComp)
	if recComp.Code != http.StatusCreated {
		t.Fatalf("create company failed: %d %s", recComp.Code, recComp.Body.String())
	}
	var comp domain.Company
	_ = json.Unmarshal(recComp.Body.Bytes(), &comp)

	reqScan := httptest.NewRequest(http.MethodPost, "/api/v1/companies/"+comp.ID.String()+"/scan", nil)
	reqScan.Header.Set("Authorization", "Bearer "+token)
	recScan := httptest.NewRecorder()
	router.ServeHTTP(recScan, reqScan)
	if recScan.Code != http.StatusAccepted || len(enq.scanCompanies) != 1 {
		t.Fatalf("scan company failed: %d", recScan.Code)
	}

	// Seed a job, resume, and application
	jobID := uuid.New()
	st.jobs[jobID] = &domain.JobWithAssessment{
		Job: domain.Job{
			ID:             jobID,
			CompanyID:      comp.ID,
			CompanyName:    comp.Name,
			Title:          "Backend Intern",
			ApplicationURL: "https://boards.greenhouse.io/acmelabs/jobs/1",
		},
		Assessment: &domain.JobAssessment{
			ID:                 uuid.New(),
			JobID:              jobID,
			CandidateID:        st.profile.ID,
			EligibilityOutcome: domain.EligibilityPass,
			MatchScore:         90,
		},
	}
	resID := uuid.New()
	st.resumes[resID] = &domain.ResumeVersion{
		ID:          resID,
		CandidateID: st.profile.ID,
		FileName:    "resume.pdf",
		StoragePath: "/tmp/resume.pdf",
		SHA256Hash:  "deadbeef",
		IsDefault:   true,
	}
	appID := uuid.New()
	st.apps[appID] = &domain.Application{
		ID:              appID,
		JobID:           jobID,
		CandidateID:     st.profile.ID,
		ResumeVersionID: &resID,
		Status:          domain.AppStatusAwaitingApproval,
		ExecutionMode:   domain.ModeAuto,
	}

	// List jobs filtered by eligibility & min_score
	reqJobs := httptest.NewRequest(http.MethodGet, "/api/v1/jobs?eligibility=PASS&min_score=80", nil)
	reqJobs.Header.Set("Authorization", "Bearer "+token)
	recJobs := httptest.NewRecorder()
	router.ServeHTTP(recJobs, reqJobs)
	if recJobs.Code != http.StatusOK {
		t.Fatalf("list jobs failed: %d", recJobs.Code)
	}

	// Invalid application state transition returns 409
	reqBadStatus := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID.String()+"/status", strings.NewReader(`{"status":"INTERVIEW"}`))
	reqBadStatus.Header.Set("Authorization", "Bearer "+token)
	reqBadStatus.Header.Set("Content-Type", "application/json")
	recBadStatus := httptest.NewRecorder()
	router.ServeHTTP(recBadStatus, reqBadStatus)
	if recBadStatus.Code != http.StatusConflict {
		t.Fatalf("expected 409 for invalid state transition, got %d: %s", recBadStatus.Code, recBadStatus.Body.String())
	}

	// Approve application -> issues authorization and queues browser task
	reqApp := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID.String()+"/approve", strings.NewReader(`{}`))
	reqApp.Header.Set("Authorization", "Bearer "+token)
	reqApp.Header.Set("Content-Type", "application/json")
	recApp := httptest.NewRecorder()
	router.ServeHTTP(recApp, reqApp)
	if recApp.Code != http.StatusOK || len(enq.browserExecs) != 1 {
		t.Fatalf("approve failed: %d %s", recApp.Code, recApp.Body.String())
	}

	// Control plane pause & status
	reqPause := httptest.NewRequest(http.MethodPost, "/api/v1/control/applications/pause", strings.NewReader(`{"paused":true}`))
	reqPause.Header.Set("Authorization", "Bearer "+token)
	reqPause.Header.Set("Content-Type", "application/json")
	recPause := httptest.NewRecorder()
	router.ServeHTTP(recPause, reqPause)
	if recPause.Code != http.StatusOK {
		t.Fatalf("pause failed: %d", recPause.Code)
	}

	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/control/status", nil)
	reqStatus.Header.Set("Authorization", "Bearer "+token)
	recStatus := httptest.NewRecorder()
	router.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("control status failed: %d", recStatus.Code)
	}
	var ctrl domain.ControlStatus
	_ = json.Unmarshal(recStatus.Body.Bytes(), &ctrl)
	if !ctrl.ApplicationsPaused || !ctrl.DatabaseHealthy || !ctrl.RedisHealthy || !ctrl.BrowserWorkerReady {
		t.Fatalf("unexpected control status: %+v", ctrl)
	}
}
