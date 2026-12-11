package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	migrations "github.com/devansh/internpilot/db/migrations"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestEmbeddedMigrationsValid(t *testing.T) {
	list, err := ParseMigrations(migrations.FS)
	if err != nil {
		t.Fatalf("ParseMigrations(migrations.FS) unexpected error: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected at least 1 embedded migration")
	}
	first := list[0]
	if first.Version != 1 || first.Name != "init" {
		t.Fatalf("expected first migration 000001_init, got %06d_%s", first.Version, first.Name)
	}

	expectedTables := []string{
		"users",
		"auth_sessions",
		"candidate_profiles",
		"preferences",
		"candidate_facts",
		"resume_versions",
		"companies",
		"job_sources",
		"jobs",
		"job_assessments",
		"applications",
		"application_answers",
		"application_events",
		"browser_tasks",
		"submission_authorizations",
		"audit_logs",
	}
	for _, tbl := range expectedTables {
		if !strings.Contains(first.UpSQL, "CREATE TABLE IF NOT EXISTS "+tbl) {
			t.Errorf("000001_init.up.sql missing CREATE TABLE IF NOT EXISTS %s", tbl)
		}
		if !strings.Contains(first.DownSQL, "DROP TABLE IF EXISTS "+tbl) {
			t.Errorf("000001_init.down.sql missing DROP TABLE IF EXISTS %s", tbl)
		}
	}

	// Verify key constraints required by architecture & contracts.
	requiredSnippets := []string{
		"min_stipend_monthly BIGINT",
		"dedupe_key TEXT UNIQUE NOT NULL",
		"UNIQUE (job_id, candidate_id)",
		"UNIQUE (company_id, source_type, external_job_id)",
		"UNIQUE (job_id, candidate_id, input_hash)",
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(first.UpSQL, snippet) {
			t.Errorf("000001_init.up.sql missing required constraint/column snippet %q", snippet)
		}
	}
}

func TestParseMigrationsValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		fsys fstest.MapFS
	}{
		{
			name: "missing down sql",
			fsys: fstest.MapFS{
				"000001_init.up.sql": {Data: []byte("CREATE TABLE t (id INT);")},
			},
		},
		{
			name: "missing up sql",
			fsys: fstest.MapFS{
				"000001_init.down.sql": {Data: []byte("DROP TABLE t;")},
			},
		},
		{
			name: "mismatched names",
			fsys: fstest.MapFS{
				"000001_init.up.sql":    {Data: []byte("CREATE TABLE t (id INT);")},
				"000001_other.down.sql": {Data: []byte("DROP TABLE t;")},
			},
		},
		{
			name: "bad filename format",
			fsys: fstest.MapFS{
				"init.up.sql": {Data: []byte("CREATE TABLE t (id INT);")},
			},
		},
		{
			name: "non numeric version",
			fsys: fstest.MapFS{
				"abc_init.up.sql":   {Data: []byte("CREATE TABLE t (id INT);")},
				"abc_init.down.sql": {Data: []byte("DROP TABLE t;")},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseMigrations(tc.fsys); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestMapDBError(t *testing.T) {
	if err := mapDBError(nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if err := mapDBError(pgx.ErrNoRows); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := mapDBError(&pgconn.PgError{Code: "23505", Message: "duplicate"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	for _, code := range []string{"23503", "23502", "23514", "22P02"} {
		if err := mapDBError(&pgconn.PgError{Code: code, Message: "bad"}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("code %s: expected ErrInvalidInput, got %v", code, err)
		}
	}
	orig := errors.New("boom")
	if err := mapDBError(orig); !errors.Is(err, orig) {
		t.Fatalf("expected original error, got %v", err)
	}
}

func TestBuildJobListQueries(t *testing.T) {
	candID := uuid.New()
	compID := uuid.New()
	minStipend := int64(25000)
	minScore := 70
	wm := domain.WorkModeRemote
	elig := domain.EligibilityPass
	pub := domain.PubStatusActive

	filter := domain.JobFilter{
		Location:          "Bengaluru",
		CompanyID:         &compID,
		Role:              "Backend",
		MinStipend:        &minStipend,
		WorkMode:          &wm,
		MinScore:          &minScore,
		Eligibility:       &elig,
		PublicationStatus: &pub,
		Query:             "golang",
		SortBy:            "match_score",
		Order:             "asc",
		Limit:             15,
		Offset:            30,
	}

	countSQL, listSQL, args := buildJobListQueries(&candID, filter)
	if !strings.Contains(countSQL, "LEFT JOIN job_assessments a") {
		t.Fatalf("expected assessment join in countSQL: %s", countSQL)
	}
	if !strings.Contains(listSQL, "ORDER BY a.match_score ASC NULLS LAST") {
		t.Fatalf("expected match_score ASC ordering in listSQL: %s", listSQL)
	}
	if !strings.Contains(listSQL, "LIMIT $") || !strings.Contains(listSQL, "OFFSET $") {
		t.Fatalf("expected LIMIT/OFFSET in listSQL: %s", listSQL)
	}
	if gotLimit := args[len(args)-2]; gotLimit != 15 {
		t.Fatalf("expected limit 15, got %v", gotLimit)
	}
	if gotOffset := args[len(args)-1]; gotOffset != 30 {
		t.Fatalf("expected offset 30, got %v", gotOffset)
	}

	// Verify stipend and posting_date sort modes.
	_, stipendSQL, _ := buildJobListQueries(nil, domain.JobFilter{SortBy: "stipend", Order: "desc"})
	if !strings.Contains(stipendSQL, "ORDER BY j.stipend_amount DESC NULLS LAST") {
		t.Fatalf("expected stipend sort, got: %s", stipendSQL)
	}
	_, postingSQL, _ := buildJobListQueries(nil, domain.JobFilter{SortBy: "posting_date", Order: "asc"})
	if !strings.Contains(postingSQL, "ORDER BY j.posting_date ASC NULLS LAST") {
		t.Fatalf("expected posting_date sort, got: %s", postingSQL)
	}

	// Verify SQL injection attempt in SortBy/Order falls back safely.
	_, safeSQL, safeArgs := buildJobListQueries(nil, domain.JobFilter{
		SortBy: "title; DROP TABLE jobs;--",
		Order:  "DESC; DROP TABLE jobs;--",
		Limit:  5000,
		Offset: -10,
	})
	if strings.Contains(safeSQL, "DROP TABLE") {
		t.Fatalf("unsafe SortBy/Order leaked into SQL: %s", safeSQL)
	}
	if !strings.Contains(safeSQL, "ORDER BY j.created_at DESC") {
		t.Fatalf("expected safe default ordering, got: %s", safeSQL)
	}
	if safeArgs[len(safeArgs)-2] != 200 {
		t.Fatalf("expected clamped max limit 200, got %v", safeArgs[len(safeArgs)-2])
	}
	if safeArgs[len(safeArgs)-1] != 0 {
		t.Fatalf("expected clamped offset 0, got %v", safeArgs[len(safeArgs)-1])
	}
}

func TestStoreInputValidationAndErrorPaths(t *testing.T) {
	ctx := context.Background()

	if _, err := NewPGStore(ctx, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty database URL, got %v", err)
	}

	nilStore := &PGStore{}
	if err := nilStore.Ping(ctx); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for Ping on nil pool, got %v", err)
	}
	if err := nilStore.WithTx(ctx, func(domain.Store) error { return nil }); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for WithTx on nil pool, got %v", err)
	}

	stub := &stubDBTX{
		execTags: []pgconn.CommandTag{pgconn.NewCommandTag("UPDATE 0")},
		rows:     []stubRow{{err: pgx.ErrNoRows}},
	}
	s := &PGStore{db: stub}

	if err := s.Auth().CreateUser(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil user, got %v", err)
	}
	if err := s.Auth().CreateSession(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil session, got %v", err)
	}
	if err := s.Auth().RevokeSession(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for RevokeSession 0 rows, got %v", err)
	}
	if err := s.Candidates().UpsertProfile(ctx, &domain.CandidateProfile{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for zero UserID, got %v", err)
	}
	if err := s.Candidates().UpsertPreferences(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil prefs, got %v", err)
	}
	if err := s.Candidates().CreateFact(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil fact, got %v", err)
	}
	if err := s.Candidates().DeleteFact(ctx, uuid.New(), uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for DeleteFact 0 rows, got %v", err)
	}
	if err := s.Resumes().CreateResume(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil resume, got %v", err)
	}
	if err := s.Companies().CreateCompany(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil company, got %v", err)
	}
	if err := s.Companies().DeleteCompany(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for DeleteCompany 0 rows, got %v", err)
	}
	msg := "timeout"
	if err := s.Companies().RecordScanResult(ctx, uuid.New(), &msg); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for RecordScanResult 0 rows, got %v", err)
	}
	if _, _, err := s.Jobs().UpsertJobFromSource(ctx, nil, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil source/job, got %v", err)
	}
	if err := s.Assessments().SaveAssessment(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil assessment, got %v", err)
	}
	if err := s.Applications().CreateApplication(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil application, got %v", err)
	}
	if err := s.Applications().UpdateApplication(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil application update, got %v", err)
	}
	if err := s.Applications().UpsertAnswer(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil answer, got %v", err)
	}
	if err := s.Applications().AppendEvent(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil event, got %v", err)
	}
	if err := s.Applications().CreateSubmissionAuthorization(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil authz, got %v", err)
	}
	if err := s.Applications().MarkAuthorizationUsed(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for MarkAuthorizationUsed 0 rows, got %v", err)
	}
	if err := s.BrowserTasks().CreateTask(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil BrowserTask, got %v", err)
	}
	if err := s.BrowserTasks().UpdateTaskResult(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil BrowserTask update, got %v", err)
	}
	if err := s.Audit().Record(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil AuditLog, got %v", err)
	}
}

func TestRepositoriesScanningWithStubDB(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	candID := uuid.New()
	prefID := uuid.New()
	userID := uuid.New()
	jobID := uuid.New()
	compID := uuid.New()
	appID := uuid.New()
	taskID := uuid.New()

	t.Run("AuthStore", func(t *testing.T) {
		tenantID := uuid.New()
		s := &PGStore{db: &stubDBTX{
			rows: []stubRow{
				{values: []any{userID, "u@example.com", (*string)(nil), "hash", "owner", (*time.Time)(nil), (*time.Time)(nil), now, now}},
				{values: []any{uuid.New(), userID, &tenantID, "tokhash", now.Add(time.Hour), (*time.Time)(nil), "ua", "127.0.0.1", now}},
			},
		}}
		u, err := s.Auth().GetUserByEmail(ctx, "u@example.com")
		if err != nil || u.ID != userID {
			t.Fatalf("GetUserByEmail: u=%+v err=%v", u, err)
		}
		sess, err := s.Auth().GetSessionByTokenHash(ctx, "tokhash")
		if err != nil || sess.UserAgent != "ua" || sess.IPAddress != "127.0.0.1" || sess.TenantID != tenantID {
			t.Fatalf("GetSessionByTokenHash: sess=%+v err=%v", sess, err)
		}
	})

	t.Run("CandidateStore GetPreferences & ListFacts", func(t *testing.T) {
		s := &PGStore{db: &stubDBTX{
			rows: []stubRow{{
				values: []any{
					prefID, candID, (*int64)(nil), "INR",
					false, false, []byte(`{"USD":83.5}`),
					[]string{"Bengaluru"}, []string{"remote"}, []string{"Backend Intern"}, []string{"credible_startup"},
					[]int{2028}, 2, 65,
					10, domain.ExecutionMode("ASSISTED"), false, false,
					now, now,
				},
			}},
			querySets: [][]stubRow{{
				{values: []any{
					uuid.New(), candID, domain.FactSkill, "go", "Go backend",
					(*domain.SkillProficiency)(nil), []byte(`{}`), "manual", domain.FactVerified,
					(*string)(nil), now, now, now,
				}},
			}},
		}}
		prefs, err := s.Candidates().GetPreferences(ctx, candID)
		if err != nil {
			t.Fatalf("GetPreferences unexpected error: %v", err)
		}
		if prefs.MinStipendMonthly != nil {
			t.Fatalf("expected nil MinStipendMonthly, got %v", *prefs.MinStipendMonthly)
		}
		if prefs.CurrencyConversionRates["USD"] != 83.5 {
			t.Fatalf("expected USD rate 83.5, got %v", prefs.CurrencyConversionRates["USD"])
		}
		if len(prefs.AllowedWorkModes) != 1 || prefs.AllowedWorkModes[0] != domain.WorkModeRemote {
			t.Fatalf("expected remote work mode, got %v", prefs.AllowedWorkModes)
		}
		facts, err := s.Candidates().ListFacts(ctx, candID, nil, nil)
		if err != nil || len(facts) != 1 || facts[0].FactKey != "go" {
			t.Fatalf("ListFacts: facts=%+v err=%v", facts, err)
		}
	})

	t.Run("JobStore ListJobs & GetJobStats", func(t *testing.T) {
		reqChecksRaw, _ := json.Marshal([]domain.RequirementCheck{{Rule: "year", Outcome: domain.EligibilityPass, Reason: "ok"}})
		breakdownRaw, _ := json.Marshal(domain.ScoreBreakdown{TechnicalSkills: 25})
		assID := uuid.New()
		assVer := "v1"
		assHash := "h1"
		assOutcome := "PASS"
		assScore := 80
		assPrio := "HIGH"
		assConf := 0.9
		assCur := true
		appStatus := "PREPARED"

		s := &PGStore{db: &stubDBTX{
			rows: []stubRow{
				{values: []any{1}},                // ListJobs COUNT(*)
				{values: []any{5, 2}},             // GetJobStats(nil)
				{values: []any{5, 2, 3, 1, 1, 0}}, // GetJobStats(&candID)
			},
			querySets: [][]stubRow{{
				{values: []any{
					jobID, compID, "Acme", (*uuid.UUID)(nil), "dk1", "Backend Intern", (*string)(nil),
					"desc", "https://example.com/j", "https://example.com/a", (*string)(nil), []string{"Remote"},
					domain.WorkModeRemote, domain.JobTypeInternship, (*int64)(nil), (*string)(nil), (*domain.StipendPeriod)(nil),
					[]int{2}, []int{2028}, (*int)(nil), []string{"Go"}, []string{}, (*time.Time)(nil), (*time.Time)(nil),
					domain.PubStatusActive, domain.VerificationVerified, now, "ch1", []byte(`{}`), now, now,
					&assID, &jobID, &candID, &assVer, &assHash,
					&assOutcome, reqChecksRaw, &assScore, breakdownRaw, &assPrio,
					[]string{"Go"}, []string{}, []string{}, []string{}, []string{},
					[]byte(`[]`), []byte(`{}`), &assConf, (*string)(nil), (*string)(nil),
					&assCur, &now, &now, &appStatus,
				}},
			}},
		}}

		items, total, err := s.Jobs().ListJobs(ctx, &candID, domain.JobFilter{Limit: 10})
		if err != nil || total != 1 || len(items) != 1 {
			t.Fatalf("ListJobs: total=%d len=%d err=%v", total, len(items), err)
		}
		if items[0].Assessment == nil || items[0].Assessment.MatchScore != 80 {
			t.Fatalf("expected scanned assessment, got %+v", items[0].Assessment)
		}
		if items[0].ApplicationStatus == nil || *items[0].ApplicationStatus != "PREPARED" {
			t.Fatalf("expected ApplicationStatus PREPARED, got %v", items[0].ApplicationStatus)
		}

		statsNoCand, err := s.Jobs().GetJobStats(ctx, nil)
		if err != nil || statsNoCand.Total != 5 || statsNoCand.New24h != 2 {
			t.Fatalf("GetJobStats(nil): %+v err=%v", statsNoCand, err)
		}
		statsCand, err := s.Jobs().GetJobStats(ctx, &candID)
		if err != nil || statsCand.Eligible != 3 || statsCand.HighPriority != 1 {
			t.Fatalf("GetJobStats(&candID): %+v err=%v", statsCand, err)
		}
	})

	t.Run("Application, BrowserTask & Audit", func(t *testing.T) {
		usedAt := now
		s := &PGStore{db: &stubDBTX{
			execTags: []pgconn.CommandTag{pgconn.NewCommandTag("UPDATE 0")},
			rows: []stubRow{
				{values: []any{&usedAt, (*time.Time)(nil), now.Add(time.Hour)}}, // MarkAuthorizationUsed conflict
				{values: []any{3, 1, 1, 0, 1, 0, 0, 0, 0, 0, 1}},                // GetApplicationStats
				{values: []any{
					taskID, appID, "idem", domain.ModeAssisted, "https://example.com", "example.com",
					domain.BrowserTaskPending, (*string)(nil), []byte(`{}`), []byte(`{}`), []string{},
					now.Add(time.Hour), (*time.Time)(nil), (*time.Time)(nil), now, now,
				}},
			},
			querySets: [][]stubRow{{
				{values: []any{
					uuid.New(), "user", userID.String(), "login", "auth",
					(*string)(nil), (*string)(nil), (*string)(nil), []byte(`{}`), now,
				}},
			}},
		}}
		if err := s.Applications().MarkAuthorizationUsed(ctx, uuid.New()); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("expected ErrConflict for already used authorization, got %v", err)
		}
		appStats, err := s.Applications().GetApplicationStats(ctx, candID)
		if err != nil || appStats.Total != 3 || appStats.SubmittedToday != 1 {
			t.Fatalf("GetApplicationStats: %+v err=%v", appStats, err)
		}
		bt, err := s.BrowserTasks().GetTask(ctx, taskID)
		if err != nil || bt.ID != taskID || bt.ExpectedDomain != "example.com" {
			t.Fatalf("BrowserTasks.GetTask: %+v err=%v", bt, err)
		}
		logs, err := s.Audit().ListRecent(ctx, 10)
		if err != nil || len(logs) != 1 || logs[0].Action != "login" {
			t.Fatalf("Audit.ListRecent: %+v err=%v", logs, err)
		}
	})
}

type stubDBTX struct {
	execTags  []pgconn.CommandTag
	execIdx   int
	execErr   error
	rows      []stubRow
	rowIdx    int
	querySets [][]stubRow
	queryIdx  int
}

func (s *stubDBTX) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if s.execErr != nil {
		return pgconn.CommandTag{}, s.execErr
	}
	if s.execIdx < len(s.execTags) {
		tag := s.execTags[s.execIdx]
		s.execIdx++
		return tag, nil
	}
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

func (s *stubDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if s.queryIdx >= len(s.querySets) {
		return &stubRows{}, nil
	}
	set := s.querySets[s.queryIdx]
	s.queryIdx++
	return &stubRows{rows: set, idx: -1}, nil
}

func (s *stubDBTX) QueryRow(context.Context, string, ...any) pgx.Row {
	if s.rowIdx >= len(s.rows) {
		return &stubRow{err: pgx.ErrNoRows}
	}
	r := s.rows[s.rowIdx]
	s.rowIdx++
	return &r
}

type stubRow struct {
	values []any
	err    error
}

func (r *stubRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("stubRow scan mismatch: got %d dests, have %d values", len(dest), len(r.values))
	}
	for i, d := range dest {
		if err := assignScanValue(d, r.values[i]); err != nil {
			return fmt.Errorf("col %d: %w", i, err)
		}
	}
	return nil
}

type stubRows struct {
	rows []stubRow
	idx  int
}

func (r *stubRows) Close()                                       {}
func (r *stubRows) Err() error                                   { return nil }
func (r *stubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *stubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stubRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}
func (r *stubRows) Scan(dest ...any) error {
	return r.rows[r.idx].Scan(dest...)
}
func (r *stubRows) Values() ([]any, error) { return r.rows[r.idx].values, nil }
func (r *stubRows) RawValues() [][]byte    { return nil }
func (r *stubRows) Conn() *pgx.Conn        { return nil }
func (r *stubRows) TypeMap() *pgtype.Map   { return nil }

func assignScanValue(dest any, val any) error {
	dv := reflect.ValueOf(dest)
	if dv.Kind() != reflect.Ptr || dv.IsNil() {
		return fmt.Errorf("dest must be non-nil pointer, got %T", dest)
	}
	elem := dv.Elem()
	if val == nil {
		elem.Set(reflect.Zero(elem.Type()))
		return nil
	}
	vv := reflect.ValueOf(val)
	if vv.Type().AssignableTo(elem.Type()) {
		elem.Set(vv)
		return nil
	}
	if vv.Type().ConvertibleTo(elem.Type()) {
		elem.Set(vv.Convert(elem.Type()))
		return nil
	}
	return fmt.Errorf("cannot assign %T to %T", val, dest)
}
