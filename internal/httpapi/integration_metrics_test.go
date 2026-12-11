package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

func TestMetricsEndpointPrometheusFormat(t *testing.T) {
	router, _, _, token := setupTestServer(t)

	// 1. Public health check
	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", recHealth.Code)
	}

	// 2. Unauthorized request -> increments UNAUTHORIZED error metric
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil))
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /api/v1/profile, got %d", recUnauth.Code)
	}

	// 3. Validation error -> increments VALIDATION_ERROR metric
	reqBadComp := httptest.NewRequest(http.MethodPost, "/api/v1/companies", strings.NewReader(`{"name":""}`))
	reqBadComp.Header.Set("Authorization", "Bearer "+token)
	reqBadComp.Header.Set("Content-Type", "application/json")
	recBadComp := httptest.NewRecorder()
	router.ServeHTTP(recBadComp, reqBadComp)
	if recBadComp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid company payload, got %d", recBadComp.Code)
	}

	// 4. Create company and trigger both company-scoped and global discovery scans
	reqComp := httptest.NewRequest(http.MethodPost, "/api/v1/companies", strings.NewReader(`{"name":"Metrics Corp","ats_type":"greenhouse","board_identifier":"metricscorp"}`))
	reqComp.Header.Set("Authorization", "Bearer "+token)
	reqComp.Header.Set("Content-Type", "application/json")
	recComp := httptest.NewRecorder()
	router.ServeHTTP(recComp, reqComp)
	if recComp.Code != http.StatusCreated {
		t.Fatalf("create company failed: %d %s", recComp.Code, recComp.Body.String())
	}
	var comp domain.Company
	if err := json.Unmarshal(recComp.Body.Bytes(), &comp); err != nil {
		t.Fatalf("decode company: %v", err)
	}

	reqScanCo := httptest.NewRequest(http.MethodPost, "/api/v1/companies/"+comp.ID.String()+"/scan", nil)
	reqScanCo.Header.Set("Authorization", "Bearer "+token)
	recScanCo := httptest.NewRecorder()
	router.ServeHTTP(recScanCo, reqScanCo)
	if recScanCo.Code != http.StatusAccepted {
		t.Fatalf("company scan failed: %d", recScanCo.Code)
	}

	reqScanAll := httptest.NewRequest(http.MethodPost, "/api/v1/control/discovery/scan", nil)
	reqScanAll.Header.Set("Authorization", "Bearer "+token)
	recScanAll := httptest.NewRecorder()
	router.ServeHTTP(recScanAll, reqScanAll)
	if recScanAll.Code != http.StatusAccepted {
		t.Fatalf("control discovery scan failed: %d", recScanAll.Code)
	}

	// 5. Scrape GET /metrics
	recMetrics := httptest.NewRecorder()
	router.ServeHTTP(recMetrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recMetrics.Code != http.StatusOK {
		t.Fatalf("expected 200 on /metrics, got %d", recMetrics.Code)
	}
	ct := recMetrics.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Fatalf("unexpected Content-Type for /metrics: %q", ct)
	}

	body := recMetrics.Body.String()
	expectedSubstrings := []string{
		"# TYPE internpilot_http_requests_total counter",
		`internpilot_http_requests_total{method="GET",path="/healthz",status="200"} 1`,
		"# TYPE internpilot_http_request_duration_seconds histogram",
		`internpilot_http_request_duration_seconds_bucket{method="GET",path="/healthz",le="+Inf"} 1`,
		`internpilot_http_request_duration_seconds_sum{method="GET",path="/healthz"}`,
		`internpilot_http_request_duration_seconds_count{method="GET",path="/healthz"} 1`,
		"# TYPE internpilot_discovery_scans_total counter",
		`internpilot_discovery_scans_total{scope="company",result="queued"} 1`,
		`internpilot_discovery_scans_total{scope="all",result="queued"} 1`,
		"# TYPE internpilot_application_errors_total counter",
		`internpilot_application_errors_total{code="UNAUTHORIZED",status="401"} 1`,
		`internpilot_application_errors_total{code="VALIDATION_ERROR",status="400"} 1`,
	}
	for _, want := range expectedSubstrings {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q\nfull output:\n%s", want, body)
		}
	}

	// Zero PII/secrets check
	forbiddenSubstrings := []string{
		"owner@internpilot.dev",
		"super-secret-pass",
		token,
		comp.ID.String(),
	}
	for _, forbidden := range forbiddenSubstrings {
		if strings.Contains(body, forbidden) {
			t.Fatalf("metrics output leaked sensitive/high-cardinality value %q", forbidden)
		}
	}
}

func TestFullAPIWorkflowIntegration(t *testing.T) {
	router, st, enq, _ := setupTestServer(t)

	// 1. Login
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"owner@internpilot.dev","password":"super-secret-pass"}`))
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	router.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", recLogin.Code, recLogin.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(recLogin.Body.Bytes(), &loginResp); err != nil || loginResp.Token == "" {
		t.Fatalf("invalid login response: %v %s", err, recLogin.Body.String())
	}
	authHeader := "Bearer " + loginResp.Token

	doJSON := func(method, path, payload string) *httptest.ResponseRecorder {
		t.Helper()
		var bodyReader *strings.Reader
		if payload != "" {
			bodyReader = strings.NewReader(payload)
		} else {
			bodyReader = strings.NewReader("")
		}
		req := httptest.NewRequest(method, path, bodyReader)
		req.Header.Set("Authorization", authHeader)
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 2. Profile (PUT -> GET)
	profilePayload := `{
		"full_name":"Devansh Sharma",
		"email":"owner@internpilot.dev",
		"phone":"+91-9876543210",
		"location":"Bengaluru, India",
		"university":"IIIT",
		"degree":"B.Tech",
		"major":"Computer Science",
		"expected_graduation_year":2027,
		"current_academic_year":3,
		"skills":["Go","TypeScript","PostgreSQL"]
	}`
	if rec := doJSON(http.MethodPut, "/api/v1/profile", profilePayload); rec.Code != http.StatusOK {
		t.Fatalf("put profile failed: %d %s", rec.Code, rec.Body.String())
	}
	recGetProf := doJSON(http.MethodGet, "/api/v1/profile", "")
	if recGetProf.Code != http.StatusOK {
		t.Fatalf("get profile failed: %d %s", recGetProf.Code, recGetProf.Body.String())
	}
	var prof domain.CandidateProfile
	if err := json.Unmarshal(recGetProf.Body.Bytes(), &prof); err != nil || prof.FullName != "Devansh Sharma" {
		t.Fatalf("unexpected profile: %v %+v", err, prof)
	}

	// 3. Preferences (PUT -> GET)
	prefsPayload := `{
		"preferred_roles":["Backend Intern","Software Engineering Intern"],
		"preferred_cities":["Bengaluru","Remote"],
		"allowed_work_modes":["remote","hybrid"],
		"min_stipend_monthly":40000,
		"stipend_currency":"INR",
		"application_mode":"AUTO",
		"max_daily_applications":10,
		"min_relevance_score":70
	}`
	if rec := doJSON(http.MethodPut, "/api/v1/preferences", prefsPayload); rec.Code != http.StatusOK {
		t.Fatalf("put preferences failed: %d %s", rec.Code, rec.Body.String())
	}
	recGetPrefs := doJSON(http.MethodGet, "/api/v1/preferences", "")
	if recGetPrefs.Code != http.StatusOK {
		t.Fatalf("get preferences failed: %d %s", recGetPrefs.Code, recGetPrefs.Body.String())
	}
	var prefs domain.Preferences
	if err := json.Unmarshal(recGetPrefs.Body.Bytes(), &prefs); err != nil || prefs.MinStipendMonthly == nil || *prefs.MinStipendMonthly != 40000 {
		t.Fatalf("unexpected preferences: %v %+v", err, prefs)
	}

	// 4. Company (POST -> scan)
	recComp := doJSON(http.MethodPost, "/api/v1/companies", `{"name":"Workflow Corp","ats_type":"greenhouse","board_identifier":"workflowcorp"}`)
	if recComp.Code != http.StatusCreated {
		t.Fatalf("create company failed: %d %s", recComp.Code, recComp.Body.String())
	}
	var comp domain.Company
	if err := json.Unmarshal(recComp.Body.Bytes(), &comp); err != nil {
		t.Fatalf("decode company: %v", err)
	}
	if recScan := doJSON(http.MethodPost, "/api/v1/companies/"+comp.ID.String()+"/scan", ""); recScan.Code != http.StatusAccepted {
		t.Fatalf("scan company failed: %d %s", recScan.Code, recScan.Body.String())
	}

	// 5. Job (seed discovered job + assessment, verify GET /jobs and GET /jobs/{id})
	jobID := uuid.New()
	st.jobs[jobID] = &domain.JobWithAssessment{
		Job: domain.Job{
			ID:             jobID,
			CompanyID:      comp.ID,
			CompanyName:    comp.Name,
			Title:          "Backend Engineering Intern",
			ApplicationURL: "https://boards.greenhouse.io/workflowcorp/jobs/101",
		},
		Assessment: &domain.JobAssessment{
			ID:                 uuid.New(),
			JobID:              jobID,
			CandidateID:        prof.ID,
			EligibilityOutcome: domain.EligibilityPass,
			MatchScore:         92,
		},
	}
	recJobs := doJSON(http.MethodGet, "/api/v1/jobs?eligibility=PASS", "")
	if recJobs.Code != http.StatusOK || !strings.Contains(recJobs.Body.String(), jobID.String()) {
		t.Fatalf("list jobs failed: %d %s", recJobs.Code, recJobs.Body.String())
	}
	recJob := doJSON(http.MethodGet, "/api/v1/jobs/"+jobID.String(), "")
	if recJob.Code != http.StatusOK || !strings.Contains(recJob.Body.String(), "Backend Engineering Intern") {
		t.Fatalf("get job failed: %d %s", recJob.Code, recJob.Body.String())
	}

	// 6. Prepare (POST /jobs/{id}/prepare -> worker creates AWAITING_APPROVAL application)
	recPrep := doJSON(http.MethodPost, "/api/v1/jobs/"+jobID.String()+"/prepare", "")
	if recPrep.Code != http.StatusAccepted || len(enq.prepareJobs) != 1 {
		t.Fatalf("prepare job failed: %d %s (prepareJobs=%d)", recPrep.Code, recPrep.Body.String(), len(enq.prepareJobs))
	}

	resID := uuid.New()
	st.resumes[resID] = &domain.ResumeVersion{
		ID:          resID,
		CandidateID: prof.ID,
		FileName:    "devansh_resume.pdf",
		StoragePath: "/tmp/devansh_resume.pdf",
		SHA256Hash:  "abcdef123456",
		IsDefault:   true,
	}
	appID := uuid.New()
	st.apps[appID] = &domain.Application{
		ID:              appID,
		JobID:           jobID,
		CandidateID:     prof.ID,
		ResumeVersionID: &resID,
		Status:          domain.AppStatusAwaitingApproval,
		ExecutionMode:   domain.ModeAuto,
	}
	preparedStatus := string(domain.AppStatusAwaitingApproval)
	_ = st.AppendEvent(context.Background(), &domain.ApplicationEvent{
		ID:            uuid.New(),
		ApplicationID: appID,
		EventType:     "PREPARED",
		ToStatus:      &preparedStatus,
		ActorType:     "system",
	})

	// 7. Approve (POST /applications/{id}/approve)
	recApprove := doJSON(http.MethodPost, "/api/v1/applications/"+appID.String()+"/approve", `{}`)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("approve application failed: %d %s", recApprove.Code, recApprove.Body.String())
	}
	if len(enq.browserExecs) != 1 {
		t.Fatalf("expected 1 queued browser execution after approve, got %d", len(enq.browserExecs))
	}

	// 8. Events (GET /applications/{id}/events)
	recEvents := doJSON(http.MethodGet, "/api/v1/applications/"+appID.String()+"/events", "")
	if recEvents.Code != http.StatusOK {
		t.Fatalf("list application events failed: %d %s", recEvents.Code, recEvents.Body.String())
	}
	var eventsResp struct {
		Items []domain.ApplicationEvent `json:"items"`
	}
	if err := json.Unmarshal(recEvents.Body.Bytes(), &eventsResp); err != nil {
		t.Fatalf("decode events response: %v", err)
	}
	if len(eventsResp.Items) < 2 {
		t.Fatalf("expected at least 2 events (PREPARED + approval), got %d", len(eventsResp.Items))
	}
}
