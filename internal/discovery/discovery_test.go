package discovery_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/discovery"
	"github.com/devansh/internpilot/internal/discovery/adapters"
	"github.com/devansh/internpilot/internal/discovery/scheduling"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type discoveryMockStore struct {
	mu           sync.Mutex
	profile      *domain.CandidateProfile
	prefs        *domain.Preferences
	companies    map[uuid.UUID]*domain.Company
	jobsByDedupe map[string]*domain.Job
	jobsByID     map[uuid.UUID]*domain.Job
	sourcesByExt map[string]*domain.JobSource
	scanErrors   map[uuid.UUID]*string
	scanCount    map[uuid.UUID]int
}

func newDiscoveryMockStore() *discoveryMockStore {
	candID := uuid.New()
	return &discoveryMockStore{
		profile:      &domain.CandidateProfile{ID: candID, FullName: "Test"},
		prefs:        &domain.Preferences{ID: uuid.New(), CandidateID: candID},
		companies:    make(map[uuid.UUID]*domain.Company),
		jobsByDedupe: make(map[string]*domain.Job),
		jobsByID:     make(map[uuid.UUID]*domain.Job),
		sourcesByExt: make(map[string]*domain.JobSource),
		scanErrors:   make(map[uuid.UUID]*string),
		scanCount:    make(map[uuid.UUID]int),
	}
}

func (m *discoveryMockStore) WithTx(_ context.Context, fn func(domain.Store) error) error {
	return fn(m)
}
func (m *discoveryMockStore) Ping(context.Context) error            { return nil }
func (m *discoveryMockStore) Auth() domain.AuthStore                { return nil }
func (m *discoveryMockStore) Tenants() domain.TenantStore           { return nil }
func (m *discoveryMockStore) Onboarding() domain.OnboardingStore    { return nil }
func (m *discoveryMockStore) Candidates() domain.CandidateStore     { return m }
func (m *discoveryMockStore) Resumes() domain.ResumeStore           { return nil }
func (m *discoveryMockStore) Companies() domain.CompanyStore        { return m }
func (m *discoveryMockStore) Jobs() domain.JobStore                 { return m }
func (m *discoveryMockStore) Assessments() domain.AssessmentStore   { return nil }
func (m *discoveryMockStore) Applications() domain.ApplicationStore { return nil }
func (m *discoveryMockStore) BrowserTasks() domain.BrowserTaskStore { return nil }
func (m *discoveryMockStore) Audit() domain.AuditStore              { return nil }

func (m *discoveryMockStore) GetPrimaryProfile(context.Context) (*domain.CandidateProfile, error) {
	return m.profile, nil
}
func (m *discoveryMockStore) UpsertProfile(context.Context, *domain.CandidateProfile) error {
	return nil
}
func (m *discoveryMockStore) GetPreferences(context.Context, uuid.UUID) (*domain.Preferences, error) {
	return m.prefs, nil
}
func (m *discoveryMockStore) UpsertPreferences(context.Context, *domain.Preferences) error {
	return nil
}
func (m *discoveryMockStore) ListFacts(context.Context, uuid.UUID, *domain.FactCategory, *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	return nil, nil
}
func (m *discoveryMockStore) CreateFact(context.Context, *domain.CandidateFact) error { return nil }
func (m *discoveryMockStore) UpdateFact(context.Context, *domain.CandidateFact) error { return nil }
func (m *discoveryMockStore) DeleteFact(context.Context, uuid.UUID, uuid.UUID) error  { return nil }

func (m *discoveryMockStore) ListCompanies(context.Context) ([]domain.Company, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Company
	for _, c := range m.companies {
		out = append(out, *c)
	}
	return out, nil
}
func (m *discoveryMockStore) ListEnabledDueForScan(context.Context) ([]domain.Company, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Company
	for _, c := range m.companies {
		if c.Enabled {
			out = append(out, *c)
		}
	}
	return out, nil
}
func (m *discoveryMockStore) GetCompany(_ context.Context, id uuid.UUID) (*domain.Company, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.companies[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}
func (m *discoveryMockStore) CreateCompany(_ context.Context, c *domain.Company) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *c
	m.companies[c.ID] = &cp
	return nil
}
func (m *discoveryMockStore) UpdateCompany(_ context.Context, c *domain.Company) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *c
	m.companies[c.ID] = &cp
	return nil
}
func (m *discoveryMockStore) DeleteCompany(_ context.Context, id uuid.UUID) error { return nil }
func (m *discoveryMockStore) RecordScanResult(_ context.Context, id uuid.UUID, scanErr *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scanErrors[id] = scanErr
	m.scanCount[id]++
	if c, ok := m.companies[id]; ok {
		now := time.Now().UTC()
		c.LastScannedAt = &now
		c.LastError = scanErr
	}
	return nil
}

func (m *discoveryMockStore) UpsertJobFromSource(_ context.Context, src *domain.JobSource, job *domain.Job) (*domain.Job, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	srcKey := src.CompanyID.String() + "|" + src.SourceType + "|" + src.ExternalJobID
	srcCopy := *src
	m.sourcesByExt[srcKey] = &srcCopy

	if existing, ok := m.jobsByDedupe[job.DedupeKey]; ok {
		changed := existing.ContentHash != job.ContentHash
		existing.ContentHash = job.ContentHash
		existing.LastVerifiedAt = job.LastVerifiedAt
		existing.PublicationStatus = domain.PubStatusActive
		cp := *existing
		return &cp, changed, nil
	}
	cp := *job
	m.jobsByDedupe[job.DedupeKey] = &cp
	m.jobsByID[cp.ID] = &cp
	return &cp, true, nil
}

func (m *discoveryMockStore) ListJobs(context.Context, *uuid.UUID, domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	return nil, 0, nil
}
func (m *discoveryMockStore) GetJob(_ context.Context, _ *uuid.UUID, id uuid.UUID) (*domain.JobWithAssessment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobsByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &domain.JobWithAssessment{Job: *j}, nil
}
func (m *discoveryMockStore) GetJobStats(context.Context, *uuid.UUID) (*domain.JobStats, error) {
	return &domain.JobStats{}, nil
}
func (m *discoveryMockStore) MarkRemovedMissingSources(_ context.Context, companyID uuid.UUID, sourceType string, activeExternalIDs []string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := make(map[string]bool, len(activeExternalIDs))
	for _, id := range activeExternalIDs {
		active[id] = true
	}
	removed := 0
	for _, src := range m.sourcesByExt {
		if src.CompanyID == companyID && src.SourceType == sourceType && src.SourceStatus == "active" && !active[src.ExternalJobID] {
			src.SourceStatus = "removed"
			for _, j := range m.jobsByID {
				if j.CompanyID == companyID && j.OfficialJobURL == src.SourceURL {
					j.PublicationStatus = domain.PubStatusRemoved
				}
			}
			removed++
		}
	}
	return removed, nil
}

type assessEnqueuer struct {
	mu     sync.Mutex
	jobIDs []uuid.UUID
}

func (e *assessEnqueuer) EnqueueScanAll(context.Context, string, string) error { return nil }
func (e *assessEnqueuer) EnqueueScanCompany(context.Context, uuid.UUID, bool, string) error {
	return nil
}
func (e *assessEnqueuer) EnqueueAssessJob(_ context.Context, jobID, _ uuid.UUID, _ bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.jobIDs = append(e.jobIDs, jobID)
	return nil
}
func (e *assessEnqueuer) EnqueuePrepareApplication(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (e *assessEnqueuer) EnqueueBrowserExecution(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (e *assessEnqueuer) EnqueueApplicationVerify(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (e *assessEnqueuer) EnqueueResumeExtract(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func TestCrossSourceDedupeFailureIsolationAndRemovedDetection(t *testing.T) {
	st := newDiscoveryMockStore()
	enq := &assessEnqueuer{}

	ghPhase := 1
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/boards/goodco/jobs":
			if ghPhase == 1 {
				_, _ = w.Write([]byte(`{
					"jobs": [
						{
							"id": 1,
							"title": "Software Engineering Intern",
							"absolute_url": "https://boards.greenhouse.io/goodco/jobs/1",
							"updated_at": "2026-12-10T00:00:00Z",
							"content": "<p>Go &amp; Postgres</p>",
							"location": {"name": "Remote"}
						},
						{
							"id": 2,
							"title": "Cloud Infra Intern",
							"absolute_url": "https://boards.greenhouse.io/goodco/jobs/2",
							"updated_at": "2026-12-10T00:00:00Z",
							"content": "<p>Kubernetes</p>",
							"location": {"name": "Bengaluru"}
						},
						{
							"id": 3,
							"title": "Account Executive",
							"absolute_url": "https://boards.greenhouse.io/goodco/jobs/3",
							"updated_at": "2026-12-10T00:00:00Z",
							"content": "<p>Sales</p>",
							"location": {"name": "Bengaluru"}
						}
					]
				}`))
				return
			}
			// Phase 2: job 2 is removed from board!
			_, _ = w.Write([]byte(`{
				"jobs": [
					{
						"id": 1,
						"title": "Software Engineering Intern",
						"absolute_url": "https://boards.greenhouse.io/goodco/jobs/1",
						"updated_at": "2026-12-10T00:00:00Z",
						"content": "<p>Go &amp; Postgres</p>",
						"location": {"name": "Remote"}
					}
				]
			}`))
		case "/v1/boards/failco/jobs":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer ghSrv.Close()

	// Generic HTML page pointing to the EXACT same posting as GoodCo job 1 (cross-source dedupe test)
	genSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		doc := map[string]any{
			"@context": "https://schema.org/",
			"@type":    "JobPosting",
			"title":    "Software Engineering Intern",
			"url":      "https://boards.greenhouse.io/goodco/jobs/1?utm_source=careers",
		}
		b, _ := json.Marshal(doc)
		_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">` + string(b) + `</script></head></html>`))
	}))
	defer genSrv.Close()

	goodBoard := "goodco"
	failBoard := "failco"
	goodComp := &domain.Company{
		ID:              uuid.New(),
		Name:            "GoodCo",
		Slug:            "goodco",
		ATSType:         domain.ATSGreenhouse,
		BoardIdentifier: &goodBoard,
		Enabled:         true,
	}
	failComp := &domain.Company{
		ID:              uuid.New(),
		Name:            "FailCo",
		Slug:            "failco",
		ATSType:         domain.ATSGreenhouse,
		BoardIdentifier: &failBoard,
		Enabled:         true,
	}
	_ = st.CreateCompany(context.Background(), goodComp)
	_ = st.CreateCompany(context.Background(), failComp)

	reg := adapters.NewDefaultRegistry(ghSrv.Client())
	reg.Register(adapters.NewGreenhouseAdapter(ghSrv.URL, ghSrv.Client()))
	reg.Register(adapters.NewGenericCareersAdapter(genSrv.Client()))

	svc := discovery.NewService(st, reg, enq, nil, scheduling.WithMinCooldown(10*time.Minute))

	// 1) ScanAllDue runs both GoodCo and FailCo: FailCo failure is isolated, GoodCo succeeds!
	summary, err := svc.Scheduler().ScanAllDue(context.Background(), "scheduler", "req-1")
	if err != nil {
		t.Fatalf("ScanAllDue failed: %v", err)
	}
	if summary.CompaniesAttempted != 2 || summary.CompaniesSucceeded != 1 || summary.CompaniesFailed != 1 {
		t.Fatalf("expected 1 succeeded and 1 failed isolated company, got %+v", summary)
	}
	if st.scanErrors[failComp.ID] == nil {
		t.Fatalf("expected error recorded for FailCo")
	}
	if st.scanErrors[goodComp.ID] != nil {
		t.Fatalf("expected nil error for GoodCo")
	}
	// Only 2 engineering jobs stored (Account Executive excluded), and 2 assessment tasks enqueued
	if len(st.jobsByID) != 2 || len(enq.jobIDs) != 2 {
		t.Fatalf("expected 2 engineering jobs & 2 enqueued assessments, got jobs=%d enq=%d", len(st.jobsByID), len(enq.jobIDs))
	}

	// 2) Cross-source deduplication: same job via GenericCareersAdapter updates existing DedupeKey instead of duplicating!
	genURL := genSrv.URL + "/careers"
	goodComp.ATSType = domain.ATSGeneric
	goodComp.CareersURL = &genURL
	_ = st.UpdateCompany(context.Background(), goodComp)
	if _, err := svc.Scheduler().ScanCompany(context.Background(), goodComp.ID, true, "req-2"); err != nil {
		t.Fatalf("generic cross-source scan failed: %v", err)
	}
	if len(st.jobsByID) != 2 {
		t.Fatalf("cross-source duplicate must not create a 3rd job, got %d", len(st.jobsByID))
	}

	// 3) Rate limit cooldown blocks rapid non-forced rescan
	rCooldown, err := svc.Scheduler().ScanCompany(context.Background(), goodComp.ID, false, "req-3")
	if err != nil || !rCooldown.Skipped || rCooldown.SkipReason != "rate_limited" {
		t.Fatalf("expected rate-limited skip, got %+v err=%v", rCooldown, err)
	}

	// 4) Removed/expired detection: switch back to Greenhouse phase 2 (only job 1 present -> job 2 marked removed)
	goodComp.ATSType = domain.ATSGreenhouse
	_ = st.UpdateCompany(context.Background(), goodComp)
	ghPhase = 2
	r2, err := svc.Scheduler().ScanCompany(context.Background(), goodComp.ID, true, "req-4")
	if err != nil {
		t.Fatalf("phase 2 scan failed: %v", err)
	}
	if r2.RemovedMarked != 1 {
		t.Fatalf("expected 1 removed job marked, got %d", r2.RemovedMarked)
	}
	var removedCount int
	for _, j := range st.jobsByID {
		if j.PublicationStatus == domain.PubStatusRemoved {
			removedCount++
		}
	}
	if removedCount != 1 {
		t.Fatalf("expected 1 job with PublicationStatus=removed, got %d", removedCount)
	}
}
