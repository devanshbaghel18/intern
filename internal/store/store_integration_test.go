package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openIntegrationStore(t *testing.T) *PGStore {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dsn := os.Getenv("TEST_DATABASE_URL")
	candidates := []string{}
	if dsn != "" {
		candidates = append(candidates, dsn)
	} else {
		candidates = append(candidates,
			"postgres://postgres:postgres@localhost:5432/internpilot_test?sslmode=disable",
			"postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable",
		)
	}

	var (
		pool *pgxpool.Pool
		err  error
	)
	for _, url := range candidates {
		cfg, parseErr := pgxpool.ParseConfig(url)
		if parseErr != nil {
			err = parseErr
			continue
		}
		cfg.ConnConfig.ConnectTimeout = 2 * time.Second
		p, connErr := pgxpool.NewWithConfig(ctx, cfg)
		if connErr != nil {
			err = connErr
			continue
		}
		if pingErr := p.Ping(ctx); pingErr != nil {
			p.Close()
			err = pingErr
			continue
		}
		pool = p
		break
	}

	if pool == nil {
		if dsn != "" {
			t.Fatalf("TEST_DATABASE_URL is set but unreachable: %v", err)
		}
		t.Skipf("skipping PostgreSQL integration test: TEST_DATABASE_URL unset and local PostgreSQL unreachable (%v)", err)
	}

	store := NewPGStoreWithPool(pool)
	t.Cleanup(func() {
		store.Close()
	})

	// Use an isolated schema per test so concurrent or repeated runs never collide.
	schemaName := fmt.Sprintf("test_store_%s", uuid.New().String()[:8])
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatalf("create isolated test schema %s: %v", schemaName, err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, "DROP SCHEMA IF EXISTS "+schemaName+" CASCADE")
	})

	// Re-open pool with search_path pinned to the isolated schema.
	cfg := pool.Config().Copy()
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaName
	isolatedPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect isolated pool: %v", err)
	}
	isolatedStore := NewPGStoreWithPool(isolatedPool)
	t.Cleanup(func() {
		isolatedStore.Close()
	})

	if err := RunMigrations(ctx, isolatedPool); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	return isolatedStore
}

func TestIntegrationMigrationsUpDownAndIdempotency(t *testing.T) {
	s := openIntegrationStore(t)
	ctx := context.Background()

	// Running migrations again should be a no-op.
	if err := s.MigrateUp(ctx); err != nil {
		t.Fatalf("second MigrateUp failed: %v", err)
	}
	versions, err := s.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("AppliedMigrations failed: %v", err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("expected [1], got %v", versions)
	}

	// Roll back migration 1, verify tables dropped, then re-apply.
	if err := s.MigrateDown(ctx, 1); err != nil {
		t.Fatalf("MigrateDown failed: %v", err)
	}
	versions, err = s.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("AppliedMigrations after down failed: %v", err)
	}
	if len(versions) != 0 {
		t.Fatalf("expected 0 applied migrations after down, got %v", versions)
	}
	if err := s.MigrateUp(ctx); err != nil {
		t.Fatalf("re-apply MigrateUp failed: %v", err)
	}
}

func TestIntegrationWithTxCommitAndRollback(t *testing.T) {
	s := openIntegrationStore(t)
	ctx := context.Background()

	if err := s.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	// Rolled-back transaction must not persist user.
	rollbackSentinel := errors.New("force rollback")
	err := s.WithTx(ctx, func(tx domain.Store) error {
		if err := tx.Auth().CreateUser(ctx, &domain.User{
			Email:        "rollback@example.com",
			PasswordHash: "hash",
		}); err != nil {
			return err
		}
		return rollbackSentinel
	})
	if !errors.Is(err, rollbackSentinel) {
		t.Fatalf("expected rollbackSentinel, got %v", err)
	}
	if _, err := s.Auth().GetUserByEmail(ctx, "rollback@example.com"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after rollback, got %v", err)
	}

	// Nested WithTx rollback uses savepoint without aborting outer commit.
	err = s.WithTx(ctx, func(outer domain.Store) error {
		if err := outer.Auth().CreateUser(ctx, &domain.User{
			Email:        "outer@example.com",
			PasswordHash: "hash",
		}); err != nil {
			return err
		}
		_ = outer.WithTx(ctx, func(inner domain.Store) error {
			if err := inner.Auth().CreateUser(ctx, &domain.User{
				Email:        "inner@example.com",
				PasswordHash: "hash",
			}); err != nil {
				return err
			}
			return errors.New("abort inner savepoint")
		})
		return nil
	})
	if err != nil {
		t.Fatalf("outer tx failed: %v", err)
	}
	if _, err := s.Auth().GetUserByEmail(ctx, "outer@example.com"); err != nil {
		t.Fatalf("expected outer user committed, got %v", err)
	}
	if _, err := s.Auth().GetUserByEmail(ctx, "inner@example.com"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected inner user rolled back, got %v", err)
	}
}

func TestIntegrationAuthCandidateAndResumeLifecycle(t *testing.T) {
	s := openIntegrationStore(t)
	ctx := context.Background()

	// Auth user & session
	user := &domain.User{Email: "owner@internpilot.dev", PasswordHash: "$2a$12$hash"}
	if err := s.Auth().CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := s.Auth().CreateUser(ctx, &domain.User{Email: "owner@internpilot.dev", PasswordHash: "x"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate email, got %v", err)
	}
	fetchedUser, err := s.Auth().GetUserByID(ctx, user.ID)
	if err != nil || fetchedUser.Email != user.Email {
		t.Fatalf("GetUserByID mismatch: user=%+v err=%v", fetchedUser, err)
	}

	sess := &domain.AuthSession{
		UserID:    user.ID,
		TokenHash: "sha256-session-1",
		ExpiresAt: time.Now().Add(24 * time.Hour),
		UserAgent: "test-agent",
		IPAddress: "127.0.0.1",
	}
	if err := s.Auth().CreateSession(ctx, sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	gotSess, err := s.Auth().GetSessionByTokenHash(ctx, sess.TokenHash)
	if err != nil || gotSess.RevokedAt != nil {
		t.Fatalf("GetSessionByTokenHash: %+v err=%v", gotSess, err)
	}
	if err := s.Auth().RevokeSession(ctx, sess.TokenHash); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	gotSess, err = s.Auth().GetSessionByTokenHash(ctx, sess.TokenHash)
	if err != nil || gotSess.RevokedAt == nil {
		t.Fatalf("expected revoked session, got %+v err=%v", gotSess, err)
	}

	// Candidate profile & nullable preferences
	gradDate := time.Date(2028, 5, 15, 0, 0, 0, 0, time.UTC)
	profile := &domain.CandidateProfile{
		UserID:                 user.ID,
		FullName:               "Aarav Sharma",
		Email:                  "aarav@example.edu",
		Location:               "Bengaluru",
		University:             "IIIT",
		Degree:                 "B.Tech",
		Major:                  "CSE",
		CurrentAcademicYear:    2,
		ExpectedGraduationYear: 2028,
		GraduationDate:         &gradDate,
		Skills:                 []string{"Go", "PostgreSQL"},
		TechnicalInterests:     []string{"Distributed Systems"},
	}
	if err := s.Candidates().UpsertProfile(ctx, profile); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	gotProfile, err := s.Candidates().GetPrimaryProfile(ctx)
	if err != nil || gotProfile.ID != profile.ID {
		t.Fatalf("GetPrimaryProfile: %+v err=%v", gotProfile, err)
	}

	prefs := &domain.Preferences{
		CandidateID:             profile.ID,
		MinStipendMonthly:       nil, // Must remain nullable!
		StipendCurrency:         "INR",
		CurrencyConversionRates: map[string]float64{"USD": 84.0},
		PreferredCities:         []string{"Bengaluru", "Remote"},
		AllowedWorkModes:        []domain.WorkMode{domain.WorkModeRemote, domain.WorkModeHybrid},
		PreferredRoles:          []string{"Backend Intern"},
		PreferredCompanyTiers:   []domain.CompanyTier{domain.CompanyTierEstablishedTech},
		AcceptedGraduationYears: []int{2028},
		CurrentAcademicYear:     2,
		MinRelevanceScore:       60,
		MaxDailyApplications:    10,
		ApplicationMode:         domain.ModeAssisted,
	}
	if err := s.Candidates().UpsertPreferences(ctx, prefs); err != nil {
		t.Fatalf("UpsertPreferences: %v", err)
	}
	gotPrefs, err := s.Candidates().GetPreferences(ctx, profile.ID)
	if err != nil {
		t.Fatalf("GetPreferences: %v", err)
	}
	if gotPrefs.MinStipendMonthly != nil {
		t.Fatalf("expected nullable MinStipendMonthly to remain nil, got %d", *gotPrefs.MinStipendMonthly)
	}
	if gotPrefs.CurrencyConversionRates["USD"] != 84.0 {
		t.Fatalf("expected USD rate 84.0, got %v", gotPrefs.CurrencyConversionRates["USD"])
	}

	// Candidate facts
	prof := domain.ProficiencyStrongWorkingKnowledge
	fact := &domain.CandidateFact{
		CandidateID:        profile.ID,
		Category:           domain.FactSkill,
		FactKey:            "go",
		FactValue:          "Built concurrent REST APIs in Go",
		Proficiency:        &prof,
		Metadata:           json.RawMessage(`{"years":2}`),
		Source:             "manual",
		VerificationStatus: domain.FactVerified,
	}
	if err := s.Candidates().CreateFact(ctx, fact); err != nil {
		t.Fatalf("CreateFact: %v", err)
	}
	catFilter := domain.FactSkill
	statusFilter := domain.FactVerified
	facts, err := s.Candidates().ListFacts(ctx, profile.ID, &catFilter, &statusFilter)
	if err != nil || len(facts) != 1 {
		t.Fatalf("ListFacts: len=%d err=%v", len(facts), err)
	}
	fact.FactValue = "Built production-grade services in Go"
	if err := s.Candidates().UpdateFact(ctx, fact); err != nil {
		t.Fatalf("UpdateFact: %v", err)
	}
	if err := s.Candidates().DeleteFact(ctx, profile.ID, fact.ID); err != nil {
		t.Fatalf("DeleteFact: %v", err)
	}

	// Resumes & partial unique default index
	r1 := &domain.ResumeVersion{
		CandidateID:    profile.ID,
		Name:           "Backend v1",
		Specialization: domain.ResumeBackendEng,
		FileName:       "backend_v1.pdf",
		StoragePath:    "/var/lib/internpilot/resumes/r1.pdf",
		FileSizeBytes:  102400,
		SHA256Hash:     "hash1",
		IsDefault:      true,
	}
	r2 := &domain.ResumeVersion{
		CandidateID:    profile.ID,
		Name:           "Backend v2",
		Specialization: domain.ResumeBackendEng,
		FileName:       "backend_v2.pdf",
		StoragePath:    "/var/lib/internpilot/resumes/r2.pdf",
		FileSizeBytes:  112400,
		SHA256Hash:     "hash2",
		IsDefault:      true,
	}
	if err := s.Resumes().CreateResume(ctx, r1); err != nil {
		t.Fatalf("CreateResume r1: %v", err)
	}
	if err := s.Resumes().CreateResume(ctx, r2); err != nil {
		t.Fatalf("CreateResume r2: %v", err)
	}
	if r2.VersionNumber != 2 {
		t.Fatalf("expected auto-incremented version_number=2, got %d", r2.VersionNumber)
	}
	gotProfile, _ = s.Candidates().GetPrimaryProfile(ctx)
	if gotProfile.DefaultResumeID == nil || *gotProfile.DefaultResumeID != r2.ID {
		t.Fatalf("expected profile default_resume_id=%s, got %v", r2.ID, gotProfile.DefaultResumeID)
	}
	if err := s.Resumes().SetDefaultResume(ctx, profile.ID, r1.ID); err != nil {
		t.Fatalf("SetDefaultResume r1: %v", err)
	}
	if err := s.Resumes().ArchiveResume(ctx, profile.ID, r1.ID); err != nil {
		t.Fatalf("ArchiveResume r1: %v", err)
	}
	activeResumes, err := s.Resumes().ListResumes(ctx, profile.ID)
	if err != nil || len(activeResumes) != 1 || activeResumes[0].ID != r2.ID {
		t.Fatalf("expected only r2 in active ListResumes, got %+v err=%v", activeResumes, err)
	}
	if _, err := s.Resumes().GetResume(ctx, r1.ID); err != nil {
		t.Fatalf("GetResume should still return archived resume, got %v", err)
	}
}

func TestIntegrationJobsAssessmentsApplicationsAndWorkflow(t *testing.T) {
	s := openIntegrationStore(t)
	ctx := context.Background()

	user := &domain.User{Email: "cand@internpilot.dev", PasswordHash: "hash"}
	if err := s.Auth().CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	profile := &domain.CandidateProfile{
		UserID:                 user.ID,
		FullName:               "Test Candidate",
		Email:                  "cand@internpilot.dev",
		Location:               "Bengaluru",
		University:             "IIIT",
		Degree:                 "B.Tech",
		Major:                  "CSE",
		CurrentAcademicYear:    2,
		ExpectedGraduationYear: 2028,
	}
	if err := s.Candidates().UpsertProfile(ctx, profile); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}

	// Company
	company := &domain.Company{
		Name:                "Acme Cloud",
		Slug:                "acme-cloud",
		ATSType:             domain.ATSGreenhouse,
		CompanyTier:         domain.CompanyTierEstablishedTech,
		Enabled:             true,
		ScanIntervalMinutes: 60,
	}
	if err := s.Companies().CreateCompany(ctx, company); err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	due, err := s.Companies().ListEnabledDueForScan(ctx)
	if err != nil || len(due) != 1 {
		t.Fatalf("ListEnabledDueForScan: len=%d err=%v", len(due), err)
	}
	scanErr := "http 503"
	if err := s.Companies().RecordScanResult(ctx, company.ID, &scanErr); err != nil {
		t.Fatalf("RecordScanResult err: %v", err)
	}
	gotComp, _ := s.Companies().GetCompany(ctx, company.ID)
	if gotComp.ConsecutiveFailures != 1 {
		t.Fatalf("expected consecutive_failures=1, got %d", gotComp.ConsecutiveFailures)
	}
	if err := s.Companies().RecordScanResult(ctx, company.ID, nil); err != nil {
		t.Fatalf("RecordScanResult ok: %v", err)
	}
	gotComp, _ = s.Companies().GetCompany(ctx, company.ID)
	if gotComp.ConsecutiveFailures != 0 || gotComp.LastError != nil {
		t.Fatalf("expected consecutive_failures=0 and nil LastError, got %+v", gotComp)
	}

	// Job upsert + deduplication
	stipend := int64(50000)
	currency := "INR"
	period := domain.StipendMonthly
	now := time.Now().UTC()
	src := &domain.JobSource{
		CompanyID:     company.ID,
		SourceType:    "greenhouse",
		ExternalJobID: "gh-101",
		SourceURL:     "https://boards.greenhouse.io/acme/jobs/101",
		PayloadHash:   "p1",
	}
	job := &domain.Job{
		CompanyID:           company.ID,
		DedupeKey:           "acme|backend-intern|101",
		Title:               "Backend Engineering Intern",
		Description:         "Build Go microservices",
		OfficialJobURL:      "https://boards.greenhouse.io/acme/jobs/101",
		ApplicationURL:      "https://boards.greenhouse.io/acme/jobs/101#app",
		NormalizedLocations: []string{"Bengaluru"},
		WorkMode:            domain.WorkModeHybrid,
		JobType:             domain.JobTypeInternship,
		StipendAmount:       &stipend,
		StipendCurrency:     &currency,
		StipendPeriod:       &period,
		RequiredSkills:      []string{"Go", "PostgreSQL"},
		PostingDate:         &now,
		ContentHash:         "c1",
	}
	stored, created, err := s.Jobs().UpsertJobFromSource(ctx, src, job)
	if err != nil || !created {
		t.Fatalf("first UpsertJobFromSource: created=%v err=%v", created, err)
	}
	if stored.CompanyName != "Acme Cloud" {
		t.Fatalf("expected CompanyName Acme Cloud, got %q", stored.CompanyName)
	}

	// Duplicate dedupe_key updates existing row and returns created=false.
	jobDup := *job
	jobDup.ID = uuid.Nil
	jobDup.Title = "Backend Engineering Intern (Updated)"
	stored2, created2, err := s.Jobs().UpsertJobFromSource(ctx, src, &jobDup)
	if err != nil || created2 || stored2.ID != stored.ID {
		t.Fatalf("second UpsertJobFromSource: created=%v id=%s err=%v", created2, stored2.ID, err)
	}

	// Job listing before assessment exists (LEFT JOIN NULL handling)
	items, total, err := s.Jobs().ListJobs(ctx, &profile.ID, domain.JobFilter{Location: "Bengaluru"})
	if err != nil || total != 1 || len(items) != 1 || items[0].Assessment != nil {
		t.Fatalf("ListJobs before assessment: total=%d items=%+v err=%v", total, items, err)
	}

	// Assessments & partial unique is_current index
	a1 := &domain.JobAssessment{
		JobID:              stored.ID,
		CandidateID:        profile.ID,
		AssessmentVersion:  "v1",
		InputHash:          "hash-a1",
		EligibilityOutcome: domain.EligibilityPass,
		RequirementChecks:  []domain.RequirementCheck{{Rule: "grad_year", Outcome: domain.EligibilityPass, Reason: "2028 allowed"}},
		MatchScore:         85,
		ScoreBreakdown:     domain.ScoreBreakdown{TechnicalSkills: 28, Responsibility: 20, EducationExperience: 18, PreferredRole: 12, CompanyPreference: 7},
		Priority:           domain.PriorityHigh,
		MatchedSkills:      []string{"Go"},
		IsCurrent:          true,
	}
	if err := s.Assessments().SaveAssessment(ctx, a1); err != nil {
		t.Fatalf("SaveAssessment a1: %v", err)
	}
	a2 := *a1
	a2.ID = uuid.Nil
	a2.InputHash = "hash-a2"
	a2.MatchScore = 90
	if err := s.Assessments().SaveAssessment(ctx, &a2); err != nil {
		t.Fatalf("SaveAssessment a2: %v", err)
	}
	cur, err := s.Assessments().GetCurrentAssessment(ctx, stored.ID, profile.ID)
	if err != nil || cur.ID != a2.ID || cur.MatchScore != 90 {
		t.Fatalf("GetCurrentAssessment expected a2, got %+v err=%v", cur, err)
	}
	stats, err := s.Jobs().GetJobStats(ctx, &profile.ID)
	if err != nil || stats.Total != 1 || stats.Eligible != 1 || stats.HighPriority != 1 {
		t.Fatalf("GetJobStats mismatch: %+v err=%v", stats, err)
	}

	// Applications + duplicate constraint + state machine enforcement
	app := &domain.Application{
		JobID:         stored.ID,
		CandidateID:   profile.ID,
		AssessmentID:  &a2.ID,
		Status:        domain.AppStatusPrepared,
		ExecutionMode: domain.ModeAssisted,
	}
	if err := s.Applications().CreateApplication(ctx, app); err != nil {
		t.Fatalf("CreateApplication: %v", err)
	}
	dupApp := &domain.Application{
		JobID:       stored.ID,
		CandidateID: profile.ID,
		Status:      domain.AppStatusPrepared,
	}
	if err := s.Applications().CreateApplication(ctx, dupApp); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate (job_id, candidate_id), got %v", err)
	}

	// Invalid transition PREPARED -> OFFER must return ErrInvalidStateTransition.
	invalidApp := *app
	invalidApp.Status = domain.AppStatusOffer
	if err := s.Applications().UpdateApplication(ctx, &invalidApp); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition, got %v", err)
	}

	// Valid transition PREPARED -> AWAITING_APPROVAL
	app.Status = domain.AppStatusAwaitingApproval
	if err := s.Applications().UpdateApplication(ctx, app); err != nil {
		t.Fatalf("UpdateApplication valid transition: %v", err)
	}

	// Answers, Events, BrowserTask, SubmissionAuthorization, AuditLog
	ans := &domain.ApplicationAnswer{
		ApplicationID:  &app.ID,
		CandidateID:    profile.ID,
		QuestionKey:    "why_company",
		QuestionText:   "Why Acme?",
		Classification: domain.ClassDraft,
		Source:         "llm",
	}
	if err := s.Applications().UpsertAnswer(ctx, ans); err != nil {
		t.Fatalf("UpsertAnswer: %v", err)
	}
	if err := s.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
		ApplicationID: app.ID,
		EventType:     "status_changed",
		ActorType:     "user",
		Message:       "Moved to awaiting approval",
	}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	events, err := s.Applications().ListEvents(ctx, app.ID)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvents: len=%d err=%v", len(events), err)
	}

	bt := &domain.BrowserTask{
		ApplicationID:  app.ID,
		IdempotencyKey: "idem-1",
		ExecutionMode:  domain.ModeAssisted,
		TargetURL:      stored.ApplicationURL,
		ExpectedDomain: "boards.greenhouse.io",
		Status:         domain.BrowserTaskPending,
		Payload:        json.RawMessage(`{"task":"fill"}`),
		ExpiresAt:      time.Now().Add(15 * time.Minute),
	}
	if err := s.BrowserTasks().CreateTask(ctx, bt); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := s.BrowserTasks().CreateTask(ctx, &domain.BrowserTask{
		ApplicationID:  app.ID,
		IdempotencyKey: "idem-1",
		ExecutionMode:  domain.ModeAssisted,
		TargetURL:      stored.ApplicationURL,
		ExpectedDomain: "boards.greenhouse.io",
		Payload:        json.RawMessage(`{}`),
		ExpiresAt:      time.Now().Add(15 * time.Minute),
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate idempotency_key, got %v", err)
	}

	authz := &domain.SubmissionAuthorization{
		ApplicationID:     app.ID,
		BrowserTaskID:     &bt.ID,
		AuthorizedBy:      user.ID.String(),
		AuthorizationType: "EXPLICIT_USER_APPROVAL",
		TokenHash:         "authz-hash-1",
		ExpiresAt:         time.Now().Add(10 * time.Minute),
	}
	if err := s.Applications().CreateSubmissionAuthorization(ctx, authz); err != nil {
		t.Fatalf("CreateSubmissionAuthorization: %v", err)
	}
	if _, err := s.Applications().GetValidAuthorization(ctx, app.ID, authz.TokenHash); err != nil {
		t.Fatalf("GetValidAuthorization: %v", err)
	}
	if err := s.Applications().MarkAuthorizationUsed(ctx, authz.ID); err != nil {
		t.Fatalf("MarkAuthorizationUsed: %v", err)
	}
	if err := s.Applications().MarkAuthorizationUsed(ctx, authz.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on reusing authorization, got %v", err)
	}

	if err := s.Audit().Record(ctx, &domain.AuditLog{
		ActorType:    "user",
		ActorID:      user.ID.String(),
		Action:       "application.approved",
		ResourceType: "application",
		Details:      json.RawMessage(`{"note":"ok"}`),
	}); err != nil {
		t.Fatalf("Audit.Record: %v", err)
	}
	logs, err := s.Audit().ListRecent(ctx, 10)
	if err != nil || len(logs) != 1 {
		t.Fatalf("Audit.ListRecent: len=%d err=%v", len(logs), err)
	}

	// MarkRemovedMissingSources should mark missing source and job as removed.
	removedCount, err := s.Jobs().MarkRemovedMissingSources(ctx, company.ID, "greenhouse", []string{})
	if err != nil || removedCount != 1 {
		t.Fatalf("MarkRemovedMissingSources: count=%d err=%v", removedCount, err)
	}
	gotJobAfterRemove, err := s.Jobs().GetJob(ctx, &profile.ID, stored.ID)
	if err != nil || gotJobAfterRemove.Job.PublicationStatus != domain.PubStatusRemoved {
		t.Fatalf("expected job publication_status=removed, got %+v err=%v", gotJobAfterRemove, err)
	}
}
