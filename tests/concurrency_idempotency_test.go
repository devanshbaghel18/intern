package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/discovery"
	"github.com/devansh/internpilot/internal/discovery/adapters"
	"github.com/devansh/internpilot/internal/discovery/normalization"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/preparation"
	"github.com/google/uuid"
)

// concurrentTestStore is a thread-safe in-memory domain.Store that models
// PostgreSQL transactional serialization (WithTx) and unique constraints
// (dedupe_key on jobs, (job_id, candidate_id) on applications).
type concurrentTestStore struct {
	txMu sync.Mutex
	mu   sync.Mutex

	profile      *domain.CandidateProfile
	prefs        *domain.Preferences
	facts        []domain.CandidateFact
	resumes      map[uuid.UUID]*domain.ResumeVersion
	companies    map[uuid.UUID]*domain.Company
	jobsByID     map[uuid.UUID]*domain.Job
	jobsByDedupe map[string]*domain.Job
	sourcesByExt map[string]*domain.JobSource
	assessments  map[string]*domain.JobAssessment
	appsByID     map[uuid.UUID]*domain.Application
	appsByJob    map[string]*domain.Application
	answers      map[uuid.UUID][]domain.ApplicationAnswer
	events       map[uuid.UUID][]domain.ApplicationEvent
	authz        map[uuid.UUID]*domain.SubmissionAuthorization
	browserTasks map[uuid.UUID]*domain.BrowserTask
	audits       []domain.AuditLog

	jobInsertCount int
	appInsertCount int
}

func newConcurrentTestStore(candID uuid.UUID) *concurrentTestStore {
	now := time.Now().UTC()
	return &concurrentTestStore{
		profile: &domain.CandidateProfile{
			ID:                     candID,
			FullName:               "Aarav Sharma",
			Email:                  "aarav@example.edu",
			Location:               "Bengaluru",
			University:             "National Institute of Technology",
			Degree:                 "B.Tech",
			Major:                  "Computer Science",
			CurrentAcademicYear:    2,
			ExpectedGraduationYear: 2029,
			CreatedAt:              now,
			UpdatedAt:              now,
		},
		prefs: &domain.Preferences{
			ID:                   uuid.New(),
			CandidateID:          candID,
			MinRelevanceScore:    60,
			MaxDailyApplications: 5,
			ApplicationMode:      domain.ModeAssisted,
			UpdatedAt:            now,
		},
		resumes:      make(map[uuid.UUID]*domain.ResumeVersion),
		companies:    make(map[uuid.UUID]*domain.Company),
		jobsByID:     make(map[uuid.UUID]*domain.Job),
		jobsByDedupe: make(map[string]*domain.Job),
		sourcesByExt: make(map[string]*domain.JobSource),
		assessments:  make(map[string]*domain.JobAssessment),
		appsByID:     make(map[uuid.UUID]*domain.Application),
		appsByJob:    make(map[string]*domain.Application),
		answers:      make(map[uuid.UUID][]domain.ApplicationAnswer),
		events:       make(map[uuid.UUID][]domain.ApplicationEvent),
		authz:        make(map[uuid.UUID]*domain.SubmissionAuthorization),
		browserTasks: make(map[uuid.UUID]*domain.BrowserTask),
	}
}

func (s *concurrentTestStore) WithTx(_ context.Context, fn func(domain.Store) error) error {
	s.txMu.Lock()
	defer s.txMu.Unlock()
	return fn(s)
}

func (s *concurrentTestStore) Ping(context.Context) error            { return nil }
func (s *concurrentTestStore) Auth() domain.AuthStore                { return nil }
func (s *concurrentTestStore) Tenants() domain.TenantStore           { return nil }
func (s *concurrentTestStore) Onboarding() domain.OnboardingStore    { return nil }
func (s *concurrentTestStore) Candidates() domain.CandidateStore     { return s }
func (s *concurrentTestStore) Resumes() domain.ResumeStore           { return s }
func (s *concurrentTestStore) Companies() domain.CompanyStore        { return s }
func (s *concurrentTestStore) Jobs() domain.JobStore                 { return s }
func (s *concurrentTestStore) Assessments() domain.AssessmentStore   { return s }
func (s *concurrentTestStore) Applications() domain.ApplicationStore { return s }
func (s *concurrentTestStore) BrowserTasks() domain.BrowserTaskStore { return s }
func (s *concurrentTestStore) Audit() domain.AuditStore              { return s }

// CandidateStore
func (s *concurrentTestStore) GetPrimaryProfile(context.Context) (*domain.CandidateProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *s.profile
	return &cp, nil
}
func (s *concurrentTestStore) UpsertProfile(_ context.Context, p *domain.CandidateProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p
	s.profile = &cp
	return nil
}
func (s *concurrentTestStore) GetPreferences(context.Context, uuid.UUID) (*domain.Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *s.prefs
	return &cp, nil
}
func (s *concurrentTestStore) UpsertPreferences(_ context.Context, p *domain.Preferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p
	s.prefs = &cp
	return nil
}
func (s *concurrentTestStore) ListFacts(context.Context, uuid.UUID, *domain.FactCategory, *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.CandidateFact, len(s.facts))
	copy(out, s.facts)
	return out, nil
}
func (s *concurrentTestStore) CreateFact(_ context.Context, f *domain.CandidateFact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.facts = append(s.facts, *f)
	return nil
}
func (s *concurrentTestStore) UpdateFact(context.Context, *domain.CandidateFact) error { return nil }
func (s *concurrentTestStore) DeleteFact(context.Context, uuid.UUID, uuid.UUID) error  { return nil }

// ResumeStore
func (s *concurrentTestStore) ListResumes(context.Context, uuid.UUID) ([]domain.ResumeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.ResumeVersion
	for _, r := range s.resumes {
		out = append(out, *r)
	}
	return out, nil
}
func (s *concurrentTestStore) GetResume(_ context.Context, id uuid.UUID) (*domain.ResumeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.resumes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *r
	return &cp, nil
}
func (s *concurrentTestStore) CreateResume(_ context.Context, r *domain.ResumeVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *r
	s.resumes[r.ID] = &cp
	return nil
}
func (s *concurrentTestStore) UpdateResume(_ context.Context, r *domain.ResumeVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *r
	s.resumes[r.ID] = &cp
	return nil
}
func (s *concurrentTestStore) SetDefaultResume(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *concurrentTestStore) ArchiveResume(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

// CompanyStore
func (s *concurrentTestStore) ListCompanies(context.Context) ([]domain.Company, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Company
	for _, c := range s.companies {
		out = append(out, *c)
	}
	return out, nil
}
func (s *concurrentTestStore) ListEnabledDueForScan(context.Context) ([]domain.Company, error) {
	return s.ListCompanies(context.Background())
}
func (s *concurrentTestStore) GetCompany(_ context.Context, id uuid.UUID) (*domain.Company, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.companies[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}
func (s *concurrentTestStore) CreateCompany(_ context.Context, c *domain.Company) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *c
	s.companies[c.ID] = &cp
	return nil
}
func (s *concurrentTestStore) UpdateCompany(_ context.Context, c *domain.Company) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *c
	s.companies[c.ID] = &cp
	return nil
}
func (s *concurrentTestStore) DeleteCompany(context.Context, uuid.UUID) error             { return nil }
func (s *concurrentTestStore) RecordScanResult(context.Context, uuid.UUID, *string) error { return nil }

// JobStore
func (s *concurrentTestStore) UpsertJobFromSource(_ context.Context, source *domain.JobSource, job *domain.Job) (*domain.Job, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	extKey := fmt.Sprintf("%s:%s:%s", source.CompanyID, source.SourceType, source.ExternalJobID)
	if existingSrc, ok := s.sourcesByExt[extKey]; ok {
		source.ID = existingSrc.ID
	} else if source.ID == uuid.Nil {
		source.ID = uuid.New()
	}
	srcCopy := *source
	s.sourcesByExt[extKey] = &srcCopy

	if existingJob, ok := s.jobsByDedupe[job.DedupeKey]; ok {
		updated := *existingJob
		updated.Title = job.Title
		updated.Description = job.Description
		updated.PublicationStatus = job.PublicationStatus
		s.jobsByDedupe[job.DedupeKey] = &updated
		s.jobsByID[updated.ID] = &updated
		cp := updated
		return &cp, false, nil
	}

	if job.ID == uuid.Nil {
		job.ID = uuid.New()
	}
	cp := *job
	s.jobsByDedupe[job.DedupeKey] = &cp
	s.jobsByID[job.ID] = &cp
	s.jobInsertCount++
	ret := cp
	return &ret, true, nil
}

func (s *concurrentTestStore) ListJobs(context.Context, *uuid.UUID, domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.JobWithAssessment
	for _, j := range s.jobsByID {
		out = append(out, domain.JobWithAssessment{Job: *j})
	}
	return out, len(out), nil
}

func (s *concurrentTestStore) GetJob(_ context.Context, candID *uuid.UUID, id uuid.UUID) (*domain.JobWithAssessment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobsByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	res := &domain.JobWithAssessment{Job: *j}
	if candID != nil {
		key := fmt.Sprintf("%s:%s", id, *candID)
		if a, ok := s.assessments[key]; ok {
			cp := *a
			res.Assessment = &cp
		}
	}
	return res, nil
}

func (s *concurrentTestStore) GetJobStats(context.Context, *uuid.UUID) (*domain.JobStats, error) {
	return &domain.JobStats{}, nil
}

func (s *concurrentTestStore) MarkRemovedMissingSources(context.Context, uuid.UUID, string, []string) (int, error) {
	return 0, nil
}

// AssessmentStore
func (s *concurrentTestStore) GetCurrentAssessment(_ context.Context, jobID, candID uuid.UUID) (*domain.JobAssessment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.assessments[fmt.Sprintf("%s:%s", jobID, candID)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (s *concurrentTestStore) GetByInputHash(context.Context, uuid.UUID, uuid.UUID, string) (*domain.JobAssessment, error) {
	return nil, domain.ErrNotFound
}
func (s *concurrentTestStore) SaveAssessment(_ context.Context, a *domain.JobAssessment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *a
	s.assessments[fmt.Sprintf("%s:%s", a.JobID, a.CandidateID)] = &cp
	return nil
}

// ApplicationStore
func (s *concurrentTestStore) ListApplications(context.Context, uuid.UUID, domain.ApplicationFilter) ([]domain.Application, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Application
	for _, a := range s.appsByID {
		out = append(out, *a)
	}
	return out, len(out), nil
}
func (s *concurrentTestStore) GetApplication(_ context.Context, id uuid.UUID) (*domain.Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.appsByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (s *concurrentTestStore) GetApplicationByJobCandidate(_ context.Context, jobID, candID uuid.UUID) (*domain.Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.appsByJob[fmt.Sprintf("%s:%s", jobID, candID)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (s *concurrentTestStore) CreateApplication(_ context.Context, app *domain.Application) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%s:%s", app.JobID, app.CandidateID)
	if _, exists := s.appsByJob[key]; exists {
		return domain.ErrConflict
	}
	cp := *app
	s.appsByID[app.ID] = &cp
	s.appsByJob[key] = &cp
	s.appInsertCount++
	return nil
}
func (s *concurrentTestStore) UpdateApplication(_ context.Context, app *domain.Application) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.appsByID[app.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *app
	s.appsByID[app.ID] = &cp
	s.appsByJob[fmt.Sprintf("%s:%s", app.JobID, app.CandidateID)] = &cp
	return nil
}
func (s *concurrentTestStore) GetApplicationStats(_ context.Context, candID uuid.UUID) (*domain.ApplicationStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var stats domain.ApplicationStats
	for _, a := range s.appsByID {
		if a.CandidateID != candID {
			continue
		}
		switch a.Status {
		case domain.AppStatusApproved, domain.AppStatusBrowserQueued, domain.AppStatusBrowserRunning, domain.AppStatusSubmitted:
			stats.SubmittedToday++
		}
	}
	return &stats, nil
}
func (s *concurrentTestStore) ListAnswers(_ context.Context, appID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ans := s.answers[appID]
	out := make([]domain.ApplicationAnswer, len(ans))
	copy(out, ans)
	return out, nil
}
func (s *concurrentTestStore) ListBankAnswers(context.Context, uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}
func (s *concurrentTestStore) UpsertAnswer(_ context.Context, ans *domain.ApplicationAnswer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ans.ApplicationID == nil {
		return nil
	}
	appID := *ans.ApplicationID
	list := s.answers[appID]
	for i := range list {
		if list[i].QuestionKey == ans.QuestionKey {
			list[i] = *ans
			s.answers[appID] = list
			return nil
		}
	}
	s.answers[appID] = append(list, *ans)
	return nil
}
func (s *concurrentTestStore) AppendEvent(_ context.Context, ev *domain.ApplicationEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[ev.ApplicationID] = append(s.events[ev.ApplicationID], *ev)
	return nil
}
func (s *concurrentTestStore) ListEvents(_ context.Context, appID uuid.UUID) ([]domain.ApplicationEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs := s.events[appID]
	out := make([]domain.ApplicationEvent, len(evs))
	copy(out, evs)
	return out, nil
}
func (s *concurrentTestStore) CreateSubmissionAuthorization(_ context.Context, authz *domain.SubmissionAuthorization) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *authz
	s.authz[authz.ID] = &cp
	return nil
}
func (s *concurrentTestStore) GetValidAuthorization(_ context.Context, appID uuid.UUID, tokenHash string) (*domain.SubmissionAuthorization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for _, a := range s.authz {
		if a.ApplicationID == appID && a.TokenHash == tokenHash && a.UsedAt == nil && a.RevokedAt == nil && a.ExpiresAt.After(now) {
			cp := *a
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (s *concurrentTestStore) MarkAuthorizationUsed(_ context.Context, authzID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.authz[authzID]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	a.UsedAt = &now
	return nil
}

// BrowserTaskStore
func (s *concurrentTestStore) CreateTask(_ context.Context, t *domain.BrowserTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *t
	s.browserTasks[t.ID] = &cp
	return nil
}
func (s *concurrentTestStore) GetTask(_ context.Context, id uuid.UUID) (*domain.BrowserTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.browserTasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *t
	return &cp, nil
}
func (s *concurrentTestStore) GetLatestForApplication(_ context.Context, appID uuid.UUID) (*domain.BrowserTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var latest *domain.BrowserTask
	for _, t := range s.browserTasks {
		if t.ApplicationID == appID {
			if latest == nil || t.CreatedAt.After(latest.CreatedAt) {
				cp := *t
				latest = &cp
			}
		}
	}
	if latest == nil {
		return nil, domain.ErrNotFound
	}
	return latest, nil
}
func (s *concurrentTestStore) UpdateTaskResult(_ context.Context, t *domain.BrowserTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *t
	s.browserTasks[t.ID] = &cp
	return nil
}

// AuditStore
func (s *concurrentTestStore) Record(_ context.Context, entry *domain.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, *entry)
	return nil
}
func (s *concurrentTestStore) ListRecent(_ context.Context, limit int) ([]domain.AuditLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 || limit > len(s.audits) {
		limit = len(s.audits)
	}
	out := make([]domain.AuditLog, limit)
	copy(out, s.audits[:limit])
	return out, nil
}

type countingEnqueuer struct {
	mu           sync.Mutex
	assessCalls  int
	browserCalls int
}

func (e *countingEnqueuer) EnqueueScanAll(context.Context, string, string) error { return nil }
func (e *concurrentTestStore) unused()                                           {}
func (e *countingEnqueuer) EnqueueScanCompany(context.Context, uuid.UUID, bool, string) error {
	return nil
}
func (e *countingEnqueuer) EnqueueAssessJob(context.Context, uuid.UUID, uuid.UUID, bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.assessCalls++
	return nil
}
func (e *countingEnqueuer) EnqueuePrepareApplication(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (e *countingEnqueuer) EnqueueBrowserExecution(context.Context, uuid.UUID, uuid.UUID, string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.browserCalls++
	return nil
}
func (e *countingEnqueuer) EnqueueApplicationVerify(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (e *countingEnqueuer) EnqueueResumeExtract(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func strPtr(s string) *string { return &s }

type noopLLM struct{}

func (n *noopLLM) ModelVersion() string { return "noop-test" }
func (n *noopLLM) GenerateJSON(context.Context, string, string, json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("not used in deterministic test")
}

func TestDuplicateJobDeduplicationAndConcurrentScans(t *testing.T) {
	companyID := uuid.New()

	// Verify deterministic DedupeKey canonicalization across URL tracking params and whitespace.
	k1 := normalization.DedupeKey(companyID, "Software Engineering Intern", "https://boards.greenhouse.io/acme/jobs/101?utm_source=linkedin")
	k2 := normalization.DedupeKey(companyID, "  software engineering   intern ", "https://boards.greenhouse.io/acme/jobs/101/")
	if k1 != k2 {
		t.Fatalf("expected identical dedupe keys for canonicalized job variants, got %s vs %s", k1, k2)
	}

	rawFixture, err := os.ReadFile(filepath.Join("..", "testdata", "ats", "greenhouse_jobs.json"))
	if err != nil {
		t.Fatalf("read greenhouse fixture: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(rawFixture)
	}))
	defer srv.Close()

	candID := uuid.New()
	store := newConcurrentTestStore(candID)
	enq := &countingEnqueuer{}

	board := "acme-test"
	company := &domain.Company{
		ID:              companyID,
		Name:            "Acme Test",
		Slug:            "acme-test",
		ATSType:         domain.ATSGreenhouse,
		BoardIdentifier: &board,
		Enabled:         true,
	}
	_ = store.CreateCompany(context.Background(), company)

	ghAdapter := adapters.NewGreenhouseAdapter(srv.URL, srv.Client())
	reg := adapters.NewDefaultRegistry(srv.Client())
	reg.Register(ghAdapter)
	svc := discovery.NewService(store, reg, enq, slog.Default())

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs <- svc.ScanCompany(context.Background(), companyID, true, fmt.Sprintf("req-%d", idx))
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent ScanCompany failed: %v", err)
		}
	}

	store.mu.Lock()
	uniqueJobs := len(store.jobsByDedupe)
	inserts := store.jobInsertCount
	store.mu.Unlock()

	if uniqueJobs == 0 {
		t.Fatal("expected discovered engineering jobs from greenhouse fixture")
	}
	if inserts != uniqueJobs {
		t.Fatalf("expected exactly %d job inserts (one per unique dedupe_key), got %d", uniqueJobs, inserts)
	}
}

func TestConcurrentApplicationCreationIdempotency(t *testing.T) {
	candID := uuid.New()
	store := newConcurrentTestStore(candID)

	jobID := uuid.New()
	store.jobsByID[jobID] = &domain.Job{
		ID:          jobID,
		CompanyID:   uuid.New(),
		CompanyName: "Acme Corp",
		Title:       "Backend Intern",
		JobType:     domain.JobTypeInternship,
	}
	resID := uuid.New()
	_ = store.CreateResume(context.Background(), &domain.ResumeVersion{
		ID:             resID,
		CandidateID:    candID,
		Name:           "Backend Resume",
		Specialization: domain.ResumeBackendEng,
		IsDefault:      true,
	})

	prepSvc := preparation.NewService(store, &noopLLM{})

	const workers = 10
	var wg sync.WaitGroup
	appIDs := make(chan uuid.UUID, workers)
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := prepSvc.PrepareApplicationWithQuestions(context.Background(), jobID, candID, nil, false)
			if err != nil {
				errs <- err
				return
			}
			appIDs <- res.Application.ID
		}()
	}
	wg.Wait()
	close(appIDs)
	close(errs)

	for err := range errs {
		if err != nil && !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("PrepareApplicationWithQuestions unexpected error: %v", err)
		}
	}

	if len(appIDs) == 0 {
		t.Fatalf("expected at least one PrepareApplicationWithQuestions call to succeed")
	}

	var firstID uuid.UUID
	for id := range appIDs {
		if firstID == uuid.Nil {
			firstID = id
		} else if id != firstID {
			t.Fatalf("expected all concurrent callers to converge on one application ID %s, got %s", firstID, id)
		}
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if store.appInsertCount != 1 {
		t.Fatalf("expected exactly 1 application created, got %d", store.appInsertCount)
	}
}

func TestConcurrentApplicationApprovalGuard(t *testing.T) {
	candID := uuid.New()
	store := newConcurrentTestStore(candID)
	enq := &countingEnqueuer{}
	svc := application.NewService(store, enq)

	jobID := uuid.New()
	appID := uuid.New()
	now := time.Now().UTC()

	store.jobsByID[jobID] = &domain.Job{
		ID:                    jobID,
		CompanyID:             uuid.New(),
		CompanyName:           "Acme Corp",
		Title:                 "Software Engineering Intern",
		OfficialJobURL:        "https://boards.greenhouse.io/acme/jobs/123",
		ApplicationURL:        "https://boards.greenhouse.io/acme/jobs/123",
		PublicationStatus:     domain.PubStatusActive,
		VerificationStatus:    domain.VerificationVerified,
		EligibleAcademicYears: []int{2},
	}
	resID := uuid.New()
	_ = store.CreateResume(context.Background(), &domain.ResumeVersion{
		ID:          resID,
		CandidateID: candID,
		Name:        "General",
		StoragePath: "/tmp/nonexistent-test-resume.pdf",
	})
	_ = store.CreateApplication(context.Background(), &domain.Application{
		ID:              appID,
		JobID:           jobID,
		CandidateID:     candID,
		ResumeVersionID: &resID,
		Status:          domain.AppStatusAwaitingApproval,
		ExecutionMode:   domain.ModeAuto,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	_ = store.UpsertAnswer(context.Background(), &domain.ApplicationAnswer{
		ID:             uuid.New(),
		ApplicationID:  &appID,
		QuestionKey:    "full_name",
		QuestionText:   "Full Name",
		AnswerText:     strPtr("Aarav Sharma"),
		Classification: domain.ClassKnown,
		HumanApproved:  true,
	})

	const workers = 12
	var wg sync.WaitGroup
	var succeeded atomic.Int32
	var invalidTransition atomic.Int32
	var otherErr atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := svc.Approve(context.Background(), appID, candID, "user-1", fmt.Sprintf("req-%d", idx), "127.0.0.1", application.ApproveInput{})
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, domain.ErrInvalidStateTransition):
				invalidTransition.Add(1)
			default:
				otherErr.Add(1)
			}
		}(i)
	}
	wg.Wait()

	if succeeded.Load() != 1 {
		t.Fatalf("expected exactly 1 concurrent approval to succeed, got %d (invalid=%d, other=%d)",
			succeeded.Load(), invalidTransition.Load(), otherErr.Load())
	}
	if invalidTransition.Load() != workers-1 {
		t.Fatalf("expected %d concurrent approvals to fail with ErrInvalidStateTransition, got %d",
			workers-1, invalidTransition.Load())
	}

	enq.mu.Lock()
	browserCalls := enq.browserCalls
	enq.mu.Unlock()
	if browserCalls != 1 {
		t.Fatalf("expected exactly 1 browser execution enqueue, got %d", browserCalls)
	}

	store.mu.Lock()
	authCount := len(store.authz)
	taskCount := len(store.browserTasks)
	store.mu.Unlock()
	if authCount != 1 || taskCount != 1 {
		t.Fatalf("expected 1 submission authorization and 1 browser task, got authz=%d tasks=%d", authCount, taskCount)
	}
}

func TestConcurrentDailyQuotaGuard(t *testing.T) {
	candID := uuid.New()
	store := newConcurrentTestStore(candID)
	store.prefs.MaxDailyApplications = 1
	_ = store.CreateResume(context.Background(), &domain.ResumeVersion{
		ID:          uuid.New(),
		CandidateID: candID,
		Name:        "General",
		StoragePath: "/tmp/nonexistent-test-resume.pdf",
		SHA256Hash:  "deadbeef",
		IsDefault:   true,
	})
	enq := &countingEnqueuer{}
	svc := application.NewService(store, enq)

	now := time.Now().UTC()
	var appIDs []uuid.UUID
	for i := 0; i < 4; i++ {
		jobID := uuid.New()
		appID := uuid.New()
		appIDs = append(appIDs, appID)
		store.jobsByID[jobID] = &domain.Job{
			ID:             jobID,
			CompanyID:      uuid.New(),
			CompanyName:    "Acme Corp",
			Title:          fmt.Sprintf("Intern Role %d", i),
			OfficialJobURL: fmt.Sprintf("https://boards.greenhouse.io/acme/jobs/%d", i),
			ApplicationURL: fmt.Sprintf("https://boards.greenhouse.io/acme/jobs/%d", i),
		}
		_ = store.CreateApplication(context.Background(), &domain.Application{
			ID:            appID,
			JobID:         jobID,
			CandidateID:   candID,
			Status:        domain.AppStatusAwaitingApproval,
			ExecutionMode: domain.ModeAssisted,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	var wg sync.WaitGroup
	var succeeded atomic.Int32
	var policyBlocked atomic.Int32

	for _, id := range appIDs {
		wg.Add(1)
		go func(appID uuid.UUID) {
			defer wg.Done()
			_, err := svc.Approve(context.Background(), appID, candID, "user-1", "req", "127.0.0.1", application.ApproveInput{})
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, domain.ErrPolicyBlocked):
				policyBlocked.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(id)
	}
	wg.Wait()

	if succeeded.Load() != 1 || policyBlocked.Load() != 3 {
		t.Fatalf("expected 1 approved and 3 policy-blocked under daily cap=1, got approved=%d blocked=%d",
			succeeded.Load(), policyBlocked.Load())
	}
}

func TestStrictStateTransitionRejection(t *testing.T) {
	candID := uuid.New()
	store := newConcurrentTestStore(candID)
	svc := application.NewService(store, &countingEnqueuer{})
	now := time.Now().UTC()

	cases := []struct {
		name   string
		status domain.ApplicationStatus
		action func(appID uuid.UUID) error
	}{
		{
			name:   "cannot approve already submitted application",
			status: domain.AppStatusSubmitted,
			action: func(appID uuid.UUID) error {
				_, err := svc.Approve(context.Background(), appID, candID, "user-1", "req", "127.0.0.1", application.ApproveInput{})
				return err
			},
		},
		{
			name:   "cannot approve rejected application",
			status: domain.AppStatusRejected,
			action: func(appID uuid.UUID) error {
				_, err := svc.Approve(context.Background(), appID, candID, "user-1", "req", "127.0.0.1", application.ApproveInput{})
				return err
			},
		},
		{
			name:   "cannot reject withdrawn application",
			status: domain.AppStatusWithdrawn,
			action: func(appID uuid.UUID) error {
				_, err := svc.Reject(context.Background(), appID, candID, "user-1", "no longer interested", "req", "127.0.0.1")
				return err
			},
		},
		{
			name:   "cannot jump awaiting_approval directly to interview",
			status: domain.AppStatusAwaitingApproval,
			action: func(appID uuid.UUID) error {
				_, err := svc.UpdateOutcomeStatus(context.Background(), appID, candID, domain.AppStatusInterview, "user-1", "interview", "", "req", "127.0.0.1")
				return err
			},
		},
		{
			name:   "cannot withdraw offer",
			status: domain.AppStatusOffer,
			action: func(appID uuid.UUID) error {
				_, err := svc.UpdateOutcomeStatus(context.Background(), appID, candID, domain.AppStatusWithdrawn, "user-1", "withdraw", "", "req", "127.0.0.1")
				return err
			},
		},
		{
			name:   "cannot edit draft after submission",
			status: domain.AppStatusSubmitted,
			action: func(appID uuid.UUID) error {
				cl := "updated cover letter"
				_, err := svc.UpdateDraft(context.Background(), appID, candID, "user-1", "req", "127.0.0.1", application.UpdateDraftInput{CoverLetter: &cl})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appID := uuid.New()
			_ = store.CreateApplication(context.Background(), &domain.Application{
				ID:            appID,
				JobID:         uuid.New(),
				CandidateID:   candID,
				Status:        tc.status,
				ExecutionMode: domain.ModeAssisted,
				CreatedAt:     now,
				UpdatedAt:     now,
			})
			err := tc.action(appID)
			if !errors.Is(err, domain.ErrInvalidStateTransition) {
				t.Fatalf("expected ErrInvalidStateTransition, got %v", err)
			}
		})
	}
}
