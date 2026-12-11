package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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
	"github.com/devansh/internpilot/internal/httpapi"
	"github.com/google/uuid"
)

// tenantScopedStore is an in-memory domain.Store that resolves the active user
// from auth.UserFromContext(ctx) and enforces strict per-tenant/per-candidate
// isolation across all tenant-owned resources while keeping companies & jobs global.
type tenantScopedStore struct {
	mu           sync.Mutex
	users        map[uuid.UUID]*domain.User
	usersByEmail map[string]*domain.User
	sessions     map[string]*domain.AuthSession
	candByUser   map[uuid.UUID]uuid.UUID
	profiles     map[uuid.UUID]*domain.CandidateProfile
	prefs        map[uuid.UUID]*domain.Preferences
	facts        map[uuid.UUID]*domain.CandidateFact
	resumes      map[uuid.UUID]*domain.ResumeVersion
	companies    map[uuid.UUID]*domain.Company
	jobs         map[uuid.UUID]*domain.Job
	assessments  map[string]*domain.JobAssessment // key: jobID|candID
	apps         map[uuid.UUID]*domain.Application
	answers      map[uuid.UUID][]domain.ApplicationAnswer
	events       map[uuid.UUID][]domain.ApplicationEvent
	authz        map[uuid.UUID]*domain.SubmissionAuthorization
	browserTasks map[uuid.UUID]*domain.BrowserTask
	audits       []domain.AuditLog
}

func newTenantScopedStore() *tenantScopedStore {
	return &tenantScopedStore{
		users:        make(map[uuid.UUID]*domain.User),
		usersByEmail: make(map[string]*domain.User),
		sessions:     make(map[string]*domain.AuthSession),
		candByUser:   make(map[uuid.UUID]uuid.UUID),
		profiles:     make(map[uuid.UUID]*domain.CandidateProfile),
		prefs:        make(map[uuid.UUID]*domain.Preferences),
		facts:        make(map[uuid.UUID]*domain.CandidateFact),
		resumes:      make(map[uuid.UUID]*domain.ResumeVersion),
		companies:    make(map[uuid.UUID]*domain.Company),
		jobs:         make(map[uuid.UUID]*domain.Job),
		assessments:  make(map[string]*domain.JobAssessment),
		apps:         make(map[uuid.UUID]*domain.Application),
		answers:      make(map[uuid.UUID][]domain.ApplicationAnswer),
		events:       make(map[uuid.UUID][]domain.ApplicationEvent),
		authz:        make(map[uuid.UUID]*domain.SubmissionAuthorization),
		browserTasks: make(map[uuid.UUID]*domain.BrowserTask),
	}
}

func (s *tenantScopedStore) activeCandidateID(ctx context.Context) (uuid.UUID, bool) {
	u, ok := auth.UserFromContext(ctx)
	if !ok || u == nil {
		return uuid.Nil, false
	}
	cid, ok := s.candByUser[u.ID]
	return cid, ok
}

func (s *tenantScopedStore) WithTx(_ context.Context, fn func(domain.Store) error) error {
	return fn(s)
}
func (s *tenantScopedStore) Ping(context.Context) error            { return nil }
func (s *tenantScopedStore) Auth() domain.AuthStore                { return s }
func (s *tenantScopedStore) Tenants() domain.TenantStore           { return nil }
func (s *tenantScopedStore) Onboarding() domain.OnboardingStore    { return nil }
func (s *tenantScopedStore) Candidates() domain.CandidateStore     { return s }
func (s *tenantScopedStore) Resumes() domain.ResumeStore           { return s }
func (s *tenantScopedStore) Companies() domain.CompanyStore        { return s }
func (s *tenantScopedStore) Jobs() domain.JobStore                 { return s }
func (s *tenantScopedStore) Assessments() domain.AssessmentStore   { return s }
func (s *tenantScopedStore) Applications() domain.ApplicationStore { return s }
func (s *tenantScopedStore) BrowserTasks() domain.BrowserTaskStore { return s }
func (s *tenantScopedStore) Audit() domain.AuditStore              { return s }

// --- AuthStore ---

func (s *tenantScopedStore) GetUserByEmail(_ context.Context, email string) (*domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.usersByEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (s *tenantScopedStore) GetUserByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (s *tenantScopedStore) CreateUser(_ context.Context, user *domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *user
	s.users[cp.ID] = &cp
	s.usersByEmail[cp.Email] = &cp
	return nil
}

func (s *tenantScopedStore) UpdateUser(_ context.Context, user *domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *user
	s.users[cp.ID] = &cp
	s.usersByEmail[cp.Email] = &cp
	return nil
}

func (s *tenantScopedStore) SoftDeleteUser(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, id)
	return nil
}

func (s *tenantScopedStore) RevokeAllUserSessions(_ context.Context, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, sess := range s.sessions {
		if sess.UserID == userID {
			delete(s.sessions, k)
		}
	}
	return nil
}

func (s *tenantScopedStore) CreateSession(_ context.Context, sess *domain.AuthSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *sess
	s.sessions[cp.TokenHash] = &cp
	return nil
}

func (s *tenantScopedStore) GetSessionByTokenHash(_ context.Context, tokenHash string) (*domain.AuthSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[tokenHash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *sess
	return &cp, nil
}

func (s *tenantScopedStore) RevokeSession(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[tokenHash]; ok {
		now := time.Now().UTC()
		sess.RevokedAt = &now
	}
	return nil
}

// --- CandidateStore ---

func (s *tenantScopedStore) GetPrimaryProfile(ctx context.Context) (*domain.CandidateProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cid, ok := s.activeCandidateID(ctx)
	if !ok {
		return nil, domain.ErrNotFound
	}
	p, ok := s.profiles[cid]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *tenantScopedStore) UpsertProfile(_ context.Context, p *domain.CandidateProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p
	s.profiles[cp.ID] = &cp
	s.candByUser[cp.UserID] = cp.ID
	return nil
}

func (s *tenantScopedStore) GetPreferences(ctx context.Context, candID uuid.UUID) (*domain.Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, domain.ErrForbidden
	}
	pr, ok := s.prefs[candID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *pr
	return &cp, nil
}

func (s *tenantScopedStore) UpsertPreferences(ctx context.Context, p *domain.Preferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != p.CandidateID {
		return domain.ErrForbidden
	}
	cp := *p
	s.prefs[cp.CandidateID] = &cp
	return nil
}

func (s *tenantScopedStore) ListFacts(ctx context.Context, candID uuid.UUID, _ *domain.FactCategory, _ *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, domain.ErrForbidden
	}
	var out []domain.CandidateFact
	for _, f := range s.facts {
		if f.CandidateID == candID {
			out = append(out, *f)
		}
	}
	return out, nil
}

func (s *tenantScopedStore) CreateFact(ctx context.Context, f *domain.CandidateFact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != f.CandidateID {
		return domain.ErrForbidden
	}
	cp := *f
	s.facts[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) UpdateFact(ctx context.Context, f *domain.CandidateFact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.facts[f.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if existing.CandidateID != f.CandidateID {
		return domain.ErrForbidden
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != existing.CandidateID {
		return domain.ErrForbidden
	}
	cp := *f
	s.facts[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) DeleteFact(ctx context.Context, candID, factID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.facts[factID]
	if !ok {
		return domain.ErrNotFound
	}
	if existing.CandidateID != candID {
		return domain.ErrForbidden
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != existing.CandidateID {
		return domain.ErrForbidden
	}
	delete(s.facts, factID)
	return nil
}

// --- ResumeStore ---

func (s *tenantScopedStore) ListResumes(ctx context.Context, candID uuid.UUID) ([]domain.ResumeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, domain.ErrForbidden
	}
	var out []domain.ResumeVersion
	for _, r := range s.resumes {
		if r.CandidateID == candID {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (s *tenantScopedStore) GetResume(ctx context.Context, id uuid.UUID) (*domain.ResumeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.resumes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != r.CandidateID {
		return nil, domain.ErrForbidden
	}
	cp := *r
	return &cp, nil
}

func (s *tenantScopedStore) CreateResume(ctx context.Context, r *domain.ResumeVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != r.CandidateID {
		return domain.ErrForbidden
	}
	cp := *r
	s.resumes[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) UpdateResume(ctx context.Context, r *domain.ResumeVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.resumes[r.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != existing.CandidateID {
		return domain.ErrForbidden
	}
	cp := *r
	s.resumes[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) SetDefaultResume(ctx context.Context, candID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return domain.ErrForbidden
	}
	for _, r := range s.resumes {
		if r.CandidateID == candID {
			r.IsDefault = (r.ID == id)
		}
	}
	return nil
}

func (s *tenantScopedStore) ArchiveResume(ctx context.Context, candID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.resumes[id]
	if !ok {
		return domain.ErrNotFound
	}
	if existing.CandidateID != candID {
		return domain.ErrForbidden
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != existing.CandidateID {
		return domain.ErrForbidden
	}
	existing.IsArchived = true
	return nil
}

// --- CompanyStore (Global Shared) ---

func (s *tenantScopedStore) ListCompanies(_ context.Context) ([]domain.Company, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Company
	for _, c := range s.companies {
		out = append(out, *c)
	}
	return out, nil
}

func (s *tenantScopedStore) ListEnabledDueForScan(_ context.Context) ([]domain.Company, error) {
	return nil, nil
}

func (s *tenantScopedStore) GetCompany(_ context.Context, id uuid.UUID) (*domain.Company, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.companies[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (s *tenantScopedStore) CreateCompany(_ context.Context, c *domain.Company) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *c
	s.companies[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) UpdateCompany(_ context.Context, c *domain.Company) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *c
	s.companies[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) DeleteCompany(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.companies, id)
	return nil
}

func (s *tenantScopedStore) RecordScanResult(_ context.Context, _ uuid.UUID, _ *string) error {
	return nil
}

// --- JobStore (Global jobs, Tenant-isolated assessments) ---

func (s *tenantScopedStore) ListJobs(ctx context.Context, candID *uuid.UUID, _ domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var targetCand uuid.UUID
	if candID != nil {
		if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != *candID {
			return nil, 0, domain.ErrForbidden
		}
		targetCand = *candID
	} else if activeCID, ok := s.activeCandidateID(ctx); ok {
		targetCand = activeCID
	}

	var out []domain.JobWithAssessment
	for _, j := range s.jobs {
		var assess *domain.JobAssessment
		if targetCand != uuid.Nil {
			if a, ok := s.assessments[j.ID.String()+"|"+targetCand.String()]; ok {
				cp := *a
				assess = &cp
			}
		}
		out = append(out, domain.JobWithAssessment{Job: *j, Assessment: assess})
	}
	return out, len(out), nil
}

func (s *tenantScopedStore) GetJob(ctx context.Context, candID *uuid.UUID, jobID uuid.UUID) (*domain.JobWithAssessment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	var targetCand uuid.UUID
	if candID != nil {
		if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != *candID {
			return nil, domain.ErrForbidden
		}
		targetCand = *candID
	} else if activeCID, ok := s.activeCandidateID(ctx); ok {
		targetCand = activeCID
	}
	var assess *domain.JobAssessment
	if targetCand != uuid.Nil {
		if a, ok := s.assessments[jobID.String()+"|"+targetCand.String()]; ok {
			cp := *a
			assess = &cp
		}
	}
	return &domain.JobWithAssessment{Job: *j, Assessment: assess}, nil
}

func (s *tenantScopedStore) GetJobStats(_ context.Context, _ *uuid.UUID) (*domain.JobStats, error) {
	return &domain.JobStats{Total: len(s.jobs)}, nil
}

func (s *tenantScopedStore) UpsertJobFromSource(_ context.Context, _ *domain.JobSource, j *domain.Job) (*domain.Job, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *j
	s.jobs[cp.ID] = &cp
	return &cp, true, nil
}

func (s *tenantScopedStore) MarkRemovedMissingSources(_ context.Context, _ uuid.UUID, _ string, _ []string) (int, error) {
	return 0, nil
}

// --- AssessmentStore ---

func (s *tenantScopedStore) GetCurrentAssessment(ctx context.Context, jobID, candID uuid.UUID) (*domain.JobAssessment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, domain.ErrForbidden
	}
	a, ok := s.assessments[jobID.String()+"|"+candID.String()]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (s *tenantScopedStore) GetByInputHash(_ context.Context, _, _ uuid.UUID, _ string) (*domain.JobAssessment, error) {
	return nil, domain.ErrNotFound
}

func (s *tenantScopedStore) SaveAssessment(ctx context.Context, a *domain.JobAssessment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != a.CandidateID {
		return domain.ErrForbidden
	}
	cp := *a
	s.assessments[a.JobID.String()+"|"+a.CandidateID.String()] = &cp
	return nil
}

// --- ApplicationStore ---

func (s *tenantScopedStore) ListApplications(ctx context.Context, candID uuid.UUID, _ domain.ApplicationFilter) ([]domain.Application, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, 0, domain.ErrForbidden
	}
	var out []domain.Application
	for _, a := range s.apps {
		if a.CandidateID == candID {
			out = append(out, *a)
		}
	}
	return out, len(out), nil
}

func (s *tenantScopedStore) GetApplication(ctx context.Context, id uuid.UUID) (*domain.Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != a.CandidateID {
		return nil, domain.ErrForbidden
	}
	cp := *a
	return &cp, nil
}

func (s *tenantScopedStore) GetApplicationByJobCandidate(ctx context.Context, jobID, candID uuid.UUID) (*domain.Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != candID {
		return nil, domain.ErrForbidden
	}
	for _, a := range s.apps {
		if a.CandidateID == candID && a.JobID == jobID {
			cp := *a
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *tenantScopedStore) CreateApplication(ctx context.Context, a *domain.Application) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != a.CandidateID {
		return domain.ErrForbidden
	}
	cp := *a
	s.apps[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) UpdateApplication(ctx context.Context, a *domain.Application) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.apps[a.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != existing.CandidateID {
		return domain.ErrForbidden
	}
	cp := *a
	s.apps[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) ListAnswers(ctx context.Context, appID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if app, ok := s.apps[appID]; ok {
		if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != app.CandidateID {
			return nil, domain.ErrForbidden
		}
	}
	return append([]domain.ApplicationAnswer(nil), s.answers[appID]...), nil
}

func (s *tenantScopedStore) ListBankAnswers(_ context.Context, _ uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}

func (s *tenantScopedStore) UpsertAnswer(_ context.Context, ans *domain.ApplicationAnswer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ans.ApplicationID != nil {
		s.answers[*ans.ApplicationID] = append(s.answers[*ans.ApplicationID], *ans)
	}
	return nil
}

func (s *tenantScopedStore) ListEvents(ctx context.Context, appID uuid.UUID) ([]domain.ApplicationEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if app, ok := s.apps[appID]; ok {
		if activeCID, ok := s.activeCandidateID(ctx); ok && activeCID != app.CandidateID {
			return nil, domain.ErrForbidden
		}
	}
	return append([]domain.ApplicationEvent(nil), s.events[appID]...), nil
}

func (s *tenantScopedStore) AppendEvent(_ context.Context, e *domain.ApplicationEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[e.ApplicationID] = append(s.events[e.ApplicationID], *e)
	return nil
}

func (s *tenantScopedStore) CreateSubmissionAuthorization(_ context.Context, authz *domain.SubmissionAuthorization) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *authz
	s.authz[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) GetValidAuthorization(_ context.Context, appID uuid.UUID, tokenHash string) (*domain.SubmissionAuthorization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.authz {
		if a.ApplicationID == appID && a.TokenHash == tokenHash && a.UsedAt == nil && a.RevokedAt == nil {
			cp := *a
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *tenantScopedStore) MarkAuthorizationUsed(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.authz[id]; ok {
		now := time.Now().UTC()
		a.UsedAt = &now
	}
	return nil
}

func (s *tenantScopedStore) GetApplicationStats(_ context.Context, candID uuid.UUID) (*domain.ApplicationStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &domain.ApplicationStats{}
	for _, a := range s.apps {
		if a.CandidateID == candID {
			st.Total++
			if a.Status == domain.AppStatusSubmitted {
				st.SubmittedToday++
			}
		}
	}
	return st, nil
}

// --- BrowserTaskStore & AuditStore ---

func (s *tenantScopedStore) CreateTask(_ context.Context, bt *domain.BrowserTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *bt
	s.browserTasks[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) GetTask(_ context.Context, id uuid.UUID) (*domain.BrowserTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bt, ok := s.browserTasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *bt
	return &cp, nil
}

func (s *tenantScopedStore) UpdateTaskResult(_ context.Context, bt *domain.BrowserTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *bt
	s.browserTasks[cp.ID] = &cp
	return nil
}

func (s *tenantScopedStore) GetLatestForApplication(_ context.Context, appID uuid.UUID) (*domain.BrowserTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, bt := range s.browserTasks {
		if bt.ApplicationID == appID {
			cp := *bt
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *tenantScopedStore) Record(_ context.Context, entry *domain.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, *entry)
	return nil
}

func (s *tenantScopedStore) ListRecent(_ context.Context, limit int) ([]domain.AuditLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 || limit > len(s.audits) {
		limit = len(s.audits)
	}
	return append([]domain.AuditLog(nil), s.audits[:limit]...), nil
}

type noopEnqueuer struct{}

func (n *noopEnqueuer) EnqueueScanAll(context.Context, string, string) error { return nil }
func (n *noopEnqueuer) EnqueueScanCompany(context.Context, uuid.UUID, bool, string) error {
	return nil
}
func (n *noopEnqueuer) EnqueueAssessJob(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (n *noopEnqueuer) EnqueuePrepareApplication(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (n *noopEnqueuer) EnqueueBrowserExecution(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (n *noopEnqueuer) EnqueueApplicationVerify(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (n *noopEnqueuer) EnqueueResumeExtract(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func seedTenantUser(t *testing.T, st *tenantScopedStore, authSvc *auth.Service, email, password, fullName string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	hash, err := authSvc.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	userID := uuid.New()
	candID := uuid.New()
	now := time.Now().UTC()
	_ = st.CreateUser(context.Background(), &domain.User{
		ID:           userID,
		Email:        email,
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	_ = st.UpsertProfile(context.Background(), &domain.CandidateProfile{
		ID:                     candID,
		UserID:                 userID,
		FullName:               fullName,
		Email:                  email,
		Location:               "Bengaluru",
		University:             "Test Institute",
		Degree:                 "B.Tech",
		Major:                  "CSE",
		CurrentAcademicYear:    2,
		ExpectedGraduationYear: 2029,
		Skills:                 []string{"Go"},
		TechnicalInterests:     []string{"Backend"},
		CreatedAt:              now,
		UpdatedAt:              now,
	})
	_ = st.UpsertPreferences(context.Background(), &domain.Preferences{
		ID:                   uuid.New(),
		CandidateID:          candID,
		MinRelevanceScore:    60,
		MaxDailyApplications: 5,
		ApplicationMode:      domain.ModeAssisted,
		StipendCurrency:      "INR",
		CreatedAt:            now,
		UpdatedAt:            now,
	})
	return userID, candID
}

func loginUser(t *testing.T, router http.Handler, email, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Token == "" {
		t.Fatalf("invalid login response for %s: %v", email, err)
	}
	return resp.Token
}

func TestMultiTenantUserIsolationAcrossAPI(t *testing.T) {
	st := newTenantScopedStore()
	authSvc := auth.NewService(st, 24*time.Hour, false)
	enq := &noopEnqueuer{}
	appSvc := application.NewService(st, enq)

	resumeDir := t.TempDir()
	cfg := config.Config{
		AppEnv:              "test",
		ResumeStorageDir:    resumeDir,
		MaxResumeSizeBytes:  10 * 1024 * 1024,
		AuthLoginRatePerMin: 100,
		APIRatePerMin:       500,
		RequestTimeout:      10 * time.Second,
	}

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Config:      cfg,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:       st,
		AuthService: authSvc,
		AppService:  appSvc,
		Enqueuer:    enq,
	})

	_, candA := seedTenantUser(t, st, authSvc, "usera@alpha.edu", "PasswordAlpha1!", "Aarav Alpha")
	_, candB := seedTenantUser(t, st, authSvc, "userb@beta.edu", "PasswordBeta2!", "Bhavya Beta")

	tokenA := loginUser(t, router, "usera@alpha.edu", "PasswordAlpha1!")
	tokenB := loginUser(t, router, "userb@beta.edu", "PasswordBeta2!")

	doReq := func(token, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("Authorization", "Bearer "+token)
		// Attempt to spoof tenant_id header; server MUST ignore client-supplied tenant_id.
		req.Header.Set("X-Tenant-ID", candA.String())
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. Profile Isolation
	recProfA := doReq(tokenA, http.MethodGet, "/api/v1/profile", nil, "")
	recProfB := doReq(tokenB, http.MethodGet, "/api/v1/profile", nil, "")
	if recProfA.Code != http.StatusOK || !strings.Contains(recProfA.Body.String(), "Aarav Alpha") {
		t.Fatalf("expected User A profile, got %d %s", recProfA.Code, recProfA.Body.String())
	}
	if recProfB.Code != http.StatusOK || !strings.Contains(recProfB.Body.String(), "Bhavya Beta") || strings.Contains(recProfB.Body.String(), "Aarav Alpha") {
		t.Fatalf("User B profile leaked User A data: %d %s", recProfB.Code, recProfB.Body.String())
	}

	// 2. Preferences Isolation
	minA := int64(50000)
	minB := int64(20000)
	st.prefs[candA].MinStipendMonthly = &minA
	st.prefs[candB].MinStipendMonthly = &minB
	recPrefB := doReq(tokenB, http.MethodGet, "/api/v1/preferences", nil, "")
	if recPrefB.Code != http.StatusOK || !strings.Contains(recPrefB.Body.String(), "20000") || strings.Contains(recPrefB.Body.String(), "50000") {
		t.Fatalf("User B preferences leaked User A data: %d %s", recPrefB.Code, recPrefB.Body.String())
	}

	// 3. Skills / Candidate Facts Isolation + IDOR rejection
	factA := &domain.CandidateFact{
		ID:                 uuid.New(),
		CandidateID:        candA,
		Category:           domain.FactSkill,
		FactKey:            "go_lang",
		FactValue:          "Go 1.26 Backend",
		VerificationStatus: domain.FactVerified,
	}
	st.facts[factA.ID] = factA
	factB := &domain.CandidateFact{
		ID:                 uuid.New(),
		CandidateID:        candB,
		Category:           domain.FactSkill,
		FactKey:            "rust_lang",
		FactValue:          "Rust Systems",
		VerificationStatus: domain.FactVerified,
	}
	st.facts[factB.ID] = factB

	recFactsB := doReq(tokenB, http.MethodGet, "/api/v1/profile/facts", nil, "")
	if recFactsB.Code != http.StatusOK || strings.Contains(recFactsB.Body.String(), "Go 1.26 Backend") || !strings.Contains(recFactsB.Body.String(), "Rust Systems") {
		t.Fatalf("User B facts list leaked User A fact: %d %s", recFactsB.Code, recFactsB.Body.String())
	}
	recDelFactIDOR := doReq(tokenB, http.MethodDelete, "/api/v1/profile/facts/"+factA.ID.String(), nil, "")
	if recDelFactIDOR.Code != http.StatusForbidden && recDelFactIDOR.Code != http.StatusNotFound {
		t.Fatalf("expected 403/404 on cross-tenant fact delete, got %d", recDelFactIDOR.Code)
	}
	if _, stillExists := st.facts[factA.ID]; !stillExists {
		t.Fatalf("User A fact was deleted by User B IDOR")
	}

	// 4. Resume Upload, Isolation, and Cross-Tenant Download/Delete IDOR Rejection
	validPDFBytes, err := os.ReadFile(filepath.Join("..", "testdata", "resumes", "valid_resume.pdf"))
	if err != nil {
		t.Fatalf("read valid_resume.pdf: %v", err)
	}
	var uploadBuf bytes.Buffer
	mw := multipart.NewWriter(&uploadBuf)
	fw, _ := mw.CreateFormFile("file", "aarav_resume.pdf")
	_, _ = fw.Write(validPDFBytes)
	_ = mw.WriteField("name", "Aarav Backend Resume")
	_ = mw.Close()

	recUpA := doReq(tokenA, http.MethodPost, "/api/v1/resumes", &uploadBuf, mw.FormDataContentType())
	if recUpA.Code != http.StatusCreated {
		t.Fatalf("User A resume upload failed: %d %s", recUpA.Code, recUpA.Body.String())
	}
	var resA domain.ResumeVersion
	if err := json.Unmarshal(recUpA.Body.Bytes(), &resA); err != nil {
		t.Fatalf("decode uploaded resume: %v", err)
	}

	// Malformed spoofed PDF must be rejected with 400
	spoofedPDF, _ := os.ReadFile(filepath.Join("..", "testdata", "resumes", "malformed_spoofed.pdf"))
	var badBuf bytes.Buffer
	mwBad := multipart.NewWriter(&badBuf)
	fwBad, _ := mwBad.CreateFormFile("file", "spoofed.pdf")
	_, _ = fwBad.Write(spoofedPDF)
	_ = mwBad.Close()
	recBadUp := doReq(tokenB, http.MethodPost, "/api/v1/resumes", &badBuf, mwBad.FormDataContentType())
	if recBadUp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for spoofed PDF upload, got %d", recBadUp.Code)
	}

	recListResB := doReq(tokenB, http.MethodGet, "/api/v1/resumes", nil, "")
	if recListResB.Code != http.StatusOK || strings.Contains(recListResB.Body.String(), resA.ID.String()) {
		t.Fatalf("User B resume list leaked User A resume: %d %s", recListResB.Code, recListResB.Body.String())
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/resumes/" + resA.ID.String()},
		{http.MethodGet, "/api/v1/resumes/" + resA.ID.String() + "/download"},
		{http.MethodDelete, "/api/v1/resumes/" + resA.ID.String()},
	} {
		recIDOR := doReq(tokenB, tc.method, tc.path, nil, "")
		if recIDOR.Code != http.StatusForbidden && recIDOR.Code != http.StatusNotFound {
			t.Fatalf("expected 403/404 for cross-tenant %s %s, got %d", tc.method, tc.path, recIDOR.Code)
		}
	}

	// 5. Shared Global Job + Per-Tenant Assessment Isolation
	compID := uuid.New()
	st.companies[compID] = &domain.Company{ID: compID, Name: "Shared Corp", Slug: "shared-corp", ATSType: domain.ATSGreenhouse}
	jobID := uuid.New()
	st.jobs[jobID] = &domain.Job{
		ID:             jobID,
		CompanyID:      compID,
		CompanyName:    "Shared Corp",
		Title:          "Backend Intern",
		OfficialJobURL: "https://boards.greenhouse.io/sharedcorp/jobs/1",
		ApplicationURL: "https://boards.greenhouse.io/sharedcorp/jobs/1",
	}
	st.assessments[jobID.String()+"|"+candA.String()] = &domain.JobAssessment{
		ID:                 uuid.New(),
		JobID:              jobID,
		CandidateID:        candA,
		EligibilityOutcome: domain.EligibilityPass,
		MatchScore:         95,
		Priority:           domain.PriorityHigh,
	}
	st.assessments[jobID.String()+"|"+candB.String()] = &domain.JobAssessment{
		ID:                 uuid.New(),
		JobID:              jobID,
		CandidateID:        candB,
		EligibilityOutcome: domain.EligibilityFail,
		MatchScore:         30,
		Priority:           domain.PriorityExcluded,
	}

	recJobA := doReq(tokenA, http.MethodGet, "/api/v1/jobs/"+jobID.String(), nil, "")
	recJobB := doReq(tokenB, http.MethodGet, "/api/v1/jobs/"+jobID.String(), nil, "")
	if !strings.Contains(recJobA.Body.String(), `"match_score":95`) {
		t.Fatalf("expected User A match_score 95, got %s", recJobA.Body.String())
	}
	if !strings.Contains(recJobB.Body.String(), `"match_score":30`) || strings.Contains(recJobB.Body.String(), `"match_score":95`) {
		t.Fatalf("User B job view leaked User A assessment: %s", recJobB.Body.String())
	}

	// 6. Applications & Cross-Tenant IDOR Rejection
	appA := &domain.Application{
		ID:              uuid.New(),
		JobID:           jobID,
		CandidateID:     candA,
		ResumeVersionID: &resA.ID,
		Status:          domain.AppStatusAwaitingApproval,
		ExecutionMode:   domain.ModeAssisted,
	}
	st.apps[appA.ID] = appA
	st.events[appA.ID] = []domain.ApplicationEvent{{
		ID:            uuid.New(),
		ApplicationID: appA.ID,
		EventType:     "application.prepared",
		ActorType:     "system",
		Message:       "Prepared for User A",
	}}

	recAppsB := doReq(tokenB, http.MethodGet, "/api/v1/applications", nil, "")
	if recAppsB.Code != http.StatusOK || strings.Contains(recAppsB.Body.String(), appA.ID.String()) {
		t.Fatalf("User B applications list leaked User A application: %d %s", recAppsB.Code, recAppsB.Body.String())
	}

	idorAppReqs := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/applications/" + appA.ID.String(), ""},
		{http.MethodPut, "/api/v1/applications/" + appA.ID.String() + "/draft", `{"cover_letter":"hacked"}`},
		{http.MethodPost, "/api/v1/applications/" + appA.ID.String() + "/approve", `{}`},
		{http.MethodPost, "/api/v1/applications/" + appA.ID.String() + "/reject", `{"reason":"idor"}`},
		{http.MethodGet, "/api/v1/applications/" + appA.ID.String() + "/events", ""},
	}
	for _, tc := range idorAppReqs {
		var rBody io.Reader
		ct := ""
		if tc.body != "" {
			rBody = strings.NewReader(tc.body)
			ct = "application/json"
		}
		rec := doReq(tokenB, tc.method, tc.path+"?tenant_id="+candA.String(), rBody, ct)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Fatalf("expected 403/404 for cross-tenant %s %s, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if st.apps[appA.ID].Status != domain.AppStatusAwaitingApproval {
		t.Fatalf("User A application status mutated by User B IDOR: %s", st.apps[appA.ID].Status)
	}
	if len(st.authz) != 0 || len(st.browserTasks) != 0 {
		t.Fatalf("User B IDOR triggered unauthorized submission authorization or browser task")
	}
}

func TestApplicationServiceCrossTenantIDOR(t *testing.T) {
	st := newTenantScopedStore()
	svc := application.NewService(st, &noopEnqueuer{})
	ctx := context.Background()

	candA := uuid.New()
	candB := uuid.New()
	appA := &domain.Application{
		ID:            uuid.New(),
		JobID:         uuid.New(),
		CandidateID:   candA,
		Status:        domain.AppStatusAwaitingApproval,
		ExecutionMode: domain.ModeAssisted,
	}
	st.apps[appA.ID] = appA

	if _, err := svc.GetDetail(ctx, appA.ID, candB); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("GetDetail IDOR expected ErrForbidden, got %v", err)
	}
	if _, err := svc.UpdateDraft(ctx, appA.ID, candB, candB.String(), "req-1", "127.0.0.1", application.UpdateDraftInput{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("UpdateDraft IDOR expected ErrForbidden, got %v", err)
	}
	if _, err := svc.Approve(ctx, appA.ID, candB, candB.String(), "req-2", "127.0.0.1", application.ApproveInput{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("Approve IDOR expected ErrForbidden, got %v", err)
	}
	if _, err := svc.AuthorizeAuto(ctx, appA.ID, candB, "req-3"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("AuthorizeAuto IDOR expected ErrForbidden, got %v", err)
	}
	if _, err := svc.Reject(ctx, appA.ID, candB, candB.String(), "idor", "req-4", "127.0.0.1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("Reject IDOR expected ErrForbidden, got %v", err)
	}
}

func TestResumeFixturesManifestAndValidation(t *testing.T) {
	base := filepath.Join("..", "testdata", "resumes")
	rawManifest, err := os.ReadFile(filepath.Join(base, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var manifest struct {
		Fixtures []struct {
			File     string `json:"file"`
			MimeType string `json:"mime_type"`
			Valid    bool   `json:"valid"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	if len(manifest.Fixtures) < 6 {
		t.Fatalf("expected at least 6 resume fixtures, got %d", len(manifest.Fixtures))
	}

	for _, f := range manifest.Fixtures {
		data, err := os.ReadFile(filepath.Join(base, f.File))
		if err != nil {
			t.Fatalf("read fixture %s: %v", f.File, err)
		}
		switch f.File {
		case "valid_resume.pdf":
			if !bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Fatalf("valid_resume.pdf missing %%PDF- magic header")
			}
		case "malformed_spoofed.pdf":
			if bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Fatalf("malformed_spoofed.pdf should not have %%PDF- header")
			}
		case "valid_resume.docx":
			zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatalf("valid_resume.docx is not a valid zip: %v", err)
			}
			hasContentTypes, hasDocumentXML := false, false
			for _, zf := range zr.File {
				if zf.Name == "[Content_Types].xml" {
					hasContentTypes = true
				}
				if zf.Name == "word/document.xml" {
					hasDocumentXML = true
				}
			}
			if !hasContentTypes || !hasDocumentXML {
				t.Fatalf("valid_resume.docx missing OOXML entries (contentTypes=%v documentXML=%v)", hasContentTypes, hasDocumentXML)
			}
		case "malformed_empty.docx":
			if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
				t.Fatalf("malformed_empty.docx should fail zip.NewReader")
			}
		case "prompt_injection_resume.txt":
			if !strings.Contains(string(data), "</untrusted_resume_text>") {
				t.Fatalf("prompt_injection_resume.txt missing untrusted delimiter breakout test")
			}
		case "ambiguous_skills_resume.json":
			var ambig struct {
				Cases []struct {
					ExpectedStatus string `json:"expected_verification_status"`
				} `json:"cases"`
			}
			if err := json.Unmarshal(data, &ambig); err != nil || len(ambig.Cases) == 0 {
				t.Fatalf("invalid ambiguous_skills_resume.json: %v", err)
			}
			for _, c := range ambig.Cases {
				if c.ExpectedStatus != "PENDING_CONFIRMATION" {
					t.Fatalf("ambiguous skill case must require PENDING_CONFIRMATION, got %s", c.ExpectedStatus)
				}
			}
		}
	}
}
