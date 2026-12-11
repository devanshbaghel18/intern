package application

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type mockFullStore struct {
	mu           sync.Mutex
	profile      *domain.CandidateProfile
	prefs        *domain.Preferences
	resumes      map[uuid.UUID]*domain.ResumeVersion
	jobs         map[uuid.UUID]*domain.JobWithAssessment
	assessments  map[uuid.UUID]*domain.JobAssessment
	apps         map[uuid.UUID]*domain.Application
	answers      map[uuid.UUID][]domain.ApplicationAnswer
	events       map[uuid.UUID][]domain.ApplicationEvent
	authz        map[uuid.UUID]*domain.SubmissionAuthorization
	browserTasks map[uuid.UUID]*domain.BrowserTask
	audits       []domain.AuditLog
	stats        domain.ApplicationStats
}

func newMockFullStore(candID uuid.UUID) *mockFullStore {
	return &mockFullStore{
		resumes:      make(map[uuid.UUID]*domain.ResumeVersion),
		jobs:         make(map[uuid.UUID]*domain.JobWithAssessment),
		assessments:  make(map[uuid.UUID]*domain.JobAssessment),
		apps:         make(map[uuid.UUID]*domain.Application),
		answers:      make(map[uuid.UUID][]domain.ApplicationAnswer),
		events:       make(map[uuid.UUID][]domain.ApplicationEvent),
		authz:        make(map[uuid.UUID]*domain.SubmissionAuthorization),
		browserTasks: make(map[uuid.UUID]*domain.BrowserTask),
		profile: &domain.CandidateProfile{
			ID:                     candID,
			FullName:               "Test Candidate",
			Email:                  "test@example.edu",
			Location:               "Bengaluru",
			University:             "Test Tech",
			Degree:                 "B.Tech",
			Major:                  "CSE",
			CurrentAcademicYear:    2,
			ExpectedGraduationYear: 2029,
		},
		prefs: &domain.Preferences{
			ID:                   uuid.New(),
			CandidateID:          candID,
			MinRelevanceScore:    60,
			MaxDailyApplications: 5,
			ApplicationMode:      domain.ModeAssisted,
		},
	}
}

func (m *mockFullStore) WithTx(_ context.Context, fn func(domain.Store) error) error { return fn(m) }
func (m *mockFullStore) Ping(context.Context) error                                  { return nil }
func (m *mockFullStore) Auth() domain.AuthStore                                      { return nil }
func (m *mockFullStore) Tenants() domain.TenantStore                                 { return nil }
func (m *mockFullStore) Onboarding() domain.OnboardingStore                          { return nil }
func (m *mockFullStore) Candidates() domain.CandidateStore                           { return m }
func (m *mockFullStore) Resumes() domain.ResumeStore                                 { return m }
func (m *mockFullStore) Companies() domain.CompanyStore                              { return nil }
func (m *mockFullStore) Jobs() domain.JobStore                                       { return m }
func (m *mockFullStore) Assessments() domain.AssessmentStore                         { return m }
func (m *mockFullStore) Applications() domain.ApplicationStore                       { return m }
func (m *mockFullStore) BrowserTasks() domain.BrowserTaskStore                       { return m }
func (m *mockFullStore) Audit() domain.AuditStore                                    { return m }

func (m *mockFullStore) GetPrimaryProfile(context.Context) (*domain.CandidateProfile, error) {
	return m.profile, nil
}
func (m *mockFullStore) UpsertProfile(context.Context, *domain.CandidateProfile) error { return nil }
func (m *mockFullStore) GetPreferences(context.Context, uuid.UUID) (*domain.Preferences, error) {
	cp := *m.prefs
	return &cp, nil
}
func (m *mockFullStore) UpsertPreferences(context.Context, *domain.Preferences) error { return nil }
func (m *mockFullStore) ListFacts(context.Context, uuid.UUID, *domain.FactCategory, *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	return nil, nil
}
func (m *mockFullStore) CreateFact(context.Context, *domain.CandidateFact) error { return nil }
func (m *mockFullStore) UpdateFact(context.Context, *domain.CandidateFact) error { return nil }
func (m *mockFullStore) DeleteFact(context.Context, uuid.UUID, uuid.UUID) error  { return nil }

func (m *mockFullStore) ListResumes(context.Context, uuid.UUID) ([]domain.ResumeVersion, error) {
	var out []domain.ResumeVersion
	for _, r := range m.resumes {
		out = append(out, *r)
	}
	return out, nil
}
func (m *mockFullStore) GetResume(_ context.Context, id uuid.UUID) (*domain.ResumeVersion, error) {
	r, ok := m.resumes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *r
	return &cp, nil
}
func (m *mockFullStore) CreateResume(context.Context, *domain.ResumeVersion) error    { return nil }
func (m *mockFullStore) UpdateResume(context.Context, *domain.ResumeVersion) error    { return nil }
func (m *mockFullStore) SetDefaultResume(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (m *mockFullStore) ArchiveResume(context.Context, uuid.UUID, uuid.UUID) error    { return nil }

func (m *mockFullStore) UpsertJobFromSource(context.Context, *domain.JobSource, *domain.Job) (*domain.Job, bool, error) {
	return nil, false, nil
}
func (m *mockFullStore) ListJobs(context.Context, *uuid.UUID, domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	return nil, 0, nil
}
func (m *mockFullStore) GetJob(_ context.Context, _ *uuid.UUID, id uuid.UUID) (*domain.JobWithAssessment, error) {
	j, ok := m.jobs[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return j, nil
}
func (m *mockFullStore) GetJobStats(context.Context, *uuid.UUID) (*domain.JobStats, error) {
	return &domain.JobStats{}, nil
}
func (m *mockFullStore) MarkRemovedMissingSources(context.Context, uuid.UUID, string, []string) (int, error) {
	return 0, nil
}

func (m *mockFullStore) GetCurrentAssessment(_ context.Context, jobID, _ uuid.UUID) (*domain.JobAssessment, error) {
	a, ok := m.assessments[jobID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return a, nil
}
func (m *mockFullStore) GetByInputHash(context.Context, uuid.UUID, uuid.UUID, string) (*domain.JobAssessment, error) {
	return nil, domain.ErrNotFound
}
func (m *mockFullStore) SaveAssessment(context.Context, *domain.JobAssessment) error { return nil }

func (m *mockFullStore) ListApplications(context.Context, uuid.UUID, domain.ApplicationFilter) ([]domain.Application, int, error) {
	return nil, 0, nil
}
func (m *mockFullStore) GetApplication(_ context.Context, id uuid.UUID) (*domain.Application, error) {
	a, ok := m.apps[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *a
	return &cp, nil
}
func (m *mockFullStore) GetApplicationByJobCandidate(context.Context, uuid.UUID, uuid.UUID) (*domain.Application, error) {
	return nil, domain.ErrNotFound
}
func (m *mockFullStore) CreateApplication(_ context.Context, app *domain.Application) error {
	cp := *app
	m.apps[app.ID] = &cp
	return nil
}
func (m *mockFullStore) UpdateApplication(_ context.Context, app *domain.Application) error {
	cp := *app
	m.apps[app.ID] = &cp
	return nil
}
func (m *mockFullStore) GetApplicationStats(context.Context, uuid.UUID) (*domain.ApplicationStats, error) {
	cp := m.stats
	return &cp, nil
}
func (m *mockFullStore) ListAnswers(_ context.Context, appID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return append([]domain.ApplicationAnswer(nil), m.answers[appID]...), nil
}
func (m *mockFullStore) ListBankAnswers(context.Context, uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}
func (m *mockFullStore) UpsertAnswer(_ context.Context, ans *domain.ApplicationAnswer) error {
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
func (m *mockFullStore) AppendEvent(_ context.Context, ev *domain.ApplicationEvent) error {
	m.events[ev.ApplicationID] = append(m.events[ev.ApplicationID], *ev)
	return nil
}
func (m *mockFullStore) ListEvents(_ context.Context, appID uuid.UUID) ([]domain.ApplicationEvent, error) {
	return m.events[appID], nil
}
func (m *mockFullStore) CreateSubmissionAuthorization(_ context.Context, authz *domain.SubmissionAuthorization) error {
	cp := *authz
	m.authz[authz.ID] = &cp
	return nil
}
func (m *mockFullStore) GetValidAuthorization(_ context.Context, appID uuid.UUID, tokenHash string) (*domain.SubmissionAuthorization, error) {
	for _, a := range m.authz {
		if a.ApplicationID == appID && a.TokenHash == tokenHash && a.UsedAt == nil && a.RevokedAt == nil {
			return a, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (m *mockFullStore) MarkAuthorizationUsed(_ context.Context, authzID uuid.UUID) error {
	if a, ok := m.authz[authzID]; ok {
		now := time.Now().UTC()
		a.UsedAt = &now
	}
	return nil
}

func (m *mockFullStore) CreateTask(_ context.Context, task *domain.BrowserTask) error {
	cp := *task
	m.browserTasks[task.ID] = &cp
	return nil
}
func (m *mockFullStore) GetTask(_ context.Context, id uuid.UUID) (*domain.BrowserTask, error) {
	bt, ok := m.browserTasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *bt
	return &cp, nil
}
func (m *mockFullStore) GetLatestForApplication(_ context.Context, appID uuid.UUID) (*domain.BrowserTask, error) {
	for _, bt := range m.browserTasks {
		if bt.ApplicationID == appID {
			cp := *bt
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (m *mockFullStore) UpdateTaskResult(_ context.Context, task *domain.BrowserTask) error {
	cp := *task
	m.browserTasks[task.ID] = &cp
	return nil
}
func (m *mockFullStore) Record(_ context.Context, entry *domain.AuditLog) error {
	m.audits = append(m.audits, *entry)
	return nil
}
func (m *mockFullStore) ListRecent(context.Context, int) ([]domain.AuditLog, error) {
	return m.audits, nil
}

type mockEnqueuer struct {
	browserExecs []uuid.UUID
}

func (e *mockEnqueuer) EnqueueScanAll(context.Context, string, string) error              { return nil }
func (e *mockEnqueuer) EnqueueScanCompany(context.Context, uuid.UUID, bool, string) error { return nil }
func (e *mockEnqueuer) EnqueueAssessJob(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (e *mockEnqueuer) EnqueuePrepareApplication(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return nil
}
func (e *mockEnqueuer) EnqueueBrowserExecution(_ context.Context, taskID, _ uuid.UUID, _ string) error {
	e.browserExecs = append(e.browserExecs, taskID)
	return nil
}
func (e *mockEnqueuer) EnqueueApplicationVerify(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (e *mockEnqueuer) EnqueueResumeExtract(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func TestStateMachineAndAuthorizationPolicy(t *testing.T) {
	candID := uuid.New()
	jobID := uuid.New()
	appID := uuid.New()
	resumeID := uuid.New()

	st := newMockFullStore(candID)
	st.resumes[resumeID] = &domain.ResumeVersion{
		ID:          resumeID,
		CandidateID: candID,
		FileName:    "resume.pdf",
		StoragePath: "/data/resumes/resume.pdf",
		SHA256Hash:  "abc123",
		IsDefault:   true,
	}
	st.jobs[jobID] = &domain.JobWithAssessment{
		Job: domain.Job{
			ID:             jobID,
			CompanyName:    "Acme",
			Title:          "Backend Intern",
			ApplicationURL: "https://boards.greenhouse.io/acme/jobs/123",
		},
	}
	st.assessments[jobID] = &domain.JobAssessment{
		ID:                 uuid.New(),
		JobID:              jobID,
		CandidateID:        candID,
		EligibilityOutcome: domain.EligibilityPass,
		MatchScore:         82,
	}
	st.apps[appID] = &domain.Application{
		ID:              appID,
		JobID:           jobID,
		CandidateID:     candID,
		ResumeVersionID: &resumeID,
		Status:          domain.AppStatusAwaitingApproval,
		ExecutionMode:   domain.ModeAuto,
	}
	st.answers[appID] = []domain.ApplicationAnswer{
		{
			ID:             uuid.New(),
			ApplicationID:  &appID,
			CandidateID:    candID,
			QuestionKey:    "why_acme",
			QuestionText:   "Why Acme?",
			AnswerText:     strPtr("Great engineering culture"),
			Classification: domain.ClassDraft,
		},
	}

	enq := &mockEnqueuer{}
	svc := NewService(st, enq)
	ctx := context.Background()

	// 1) Invalid state transition blocked (AWAITING_APPROVAL -> INTERVIEW)
	if _, err := svc.UpdateOutcomeStatus(ctx, appID, candID, domain.AppStatusInterview, "user-1", "", "", "req-1", ""); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition, got %v", err)
	}

	// 2) AUTO policy blocks when answer is still DRAFT
	st.prefs.ApplicationMode = domain.ModeAuto
	if _, err := svc.AuthorizeAuto(ctx, appID, candID, "req-2"); !errors.Is(err, domain.ErrPolicyBlocked) {
		t.Fatalf("expected ErrPolicyBlocked for DRAFT answer in AUTO mode, got %v", err)
	}

	// 3) User updates and approves draft answer
	_, err := svc.UpdateDraft(ctx, appID, candID, "user-1", "req-3", "127.0.0.1", UpdateDraftInput{
		Answers: []DraftAnswerInput{
			{QuestionKey: "why_acme", AnswerText: "Approved answer", Approve: true},
		},
	})
	if err != nil {
		t.Fatalf("update draft failed: %v", err)
	}

	// 4) Daily limit check blocks when limit reached
	st.stats.SubmittedToday = 5
	if _, err := svc.AuthorizeAuto(ctx, appID, candID, "req-4"); !errors.Is(err, domain.ErrPolicyBlocked) {
		t.Fatalf("expected ErrPolicyBlocked when daily limit reached, got %v", err)
	}
	st.stats.SubmittedToday = 1

	// 5) AUTO policy succeeds and issues submission_authorization + queues browser task
	res, err := svc.AuthorizeAuto(ctx, appID, candID, "req-5")
	if err != nil {
		t.Fatalf("authorize auto failed: %v", err)
	}
	if !res.AuthorizationIssued || res.BrowserTask == nil {
		t.Fatalf("expected authorization and browser task to be created")
	}
	if res.Application.Status != domain.AppStatusBrowserQueued {
		t.Fatalf("expected BROWSER_QUEUED, got %s", res.Application.Status)
	}
	if len(enq.browserExecs) != 1 || enq.browserExecs[0] != res.BrowserTask.ID {
		t.Fatalf("expected browser task enqueued")
	}

	// Verify raw token is in BrowserTaskRequest payload and ONLY hash is stored in SubmissionAuthorization
	var taskReq domain.BrowserTaskRequest
	if err := json.Unmarshal(res.BrowserTask.Payload, &taskReq); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if taskReq.SubmissionAuthorization == nil || taskReq.SubmissionAuthorization.Token == "" {
		t.Fatalf("expected submission authorization token in task payload")
	}
	storedAuth := st.authz[taskReq.SubmissionAuthorization.AuthorizationID]
	if storedAuth == nil || storedAuth.TokenHash == taskReq.SubmissionAuthorization.Token {
		t.Fatalf("stored authorization must hash token, not store raw token")
	}

	// 6) Browser runs and completes submission -> SUBMITTED and marks authorization used
	if _, err := svc.MarkBrowserRunning(ctx, res.BrowserTask.ID); err != nil {
		t.Fatalf("mark browser running failed: %v", err)
	}
	confRef := "CONF-999"
	err = svc.HandleBrowserResult(ctx, res.BrowserTask.ID, &domain.BrowserTaskResult{
		TaskID:          res.BrowserTask.ID,
		ApplicationID:   appID,
		Status:          domain.BrowserTaskCompleted,
		Submitted:       true,
		ConfirmationRef: &confRef,
	})
	if err != nil {
		t.Fatalf("handle browser result failed: %v", err)
	}
	finalApp := st.apps[appID]
	if finalApp.Status != domain.AppStatusSubmitted || finalApp.SubmittedAt == nil {
		t.Fatalf("expected SUBMITTED with timestamp, got %s", finalApp.Status)
	}
	if storedAuth.UsedAt == nil {
		t.Fatalf("expected authorization to be marked used")
	}
}
