# InternPilot — Acceptance Criteria

This document defines the release acceptance criteria for InternPilot across domain invariants, security boundaries, reliability/concurrency, and end-to-end verification.

---

## 1. Domain & Policy Invariants

| ID | Criterion | Verification Method | Status |
|---|---|---|---|
| **AC-01** | **Nullable Minimum Stipend**: `Preferences.MinStipendMonthly` is `*int` (nullable), defaults to `nil`, never enforces a hardcoded floor, and never invents FX conversion rates. | `tests/domain_invariants_test.go` (`TestPreferencesMinStipendIsNullable`), `internal/evaluation/scoring/scorer_test.go` | Verified |
| **AC-02** | **LLM Authorization Isolation (ADR-005)**: LLMs and `browser-worker` never mint `submission_authorizations`. Only `internal/application.Service` issues single-use hashed tokens after deterministic policy checks or explicit user approval. | `internal/application/service_test.go`, `tests/concurrency_idempotency_test.go` (`TestConcurrentApplicationApprovalGuard`) | Verified |
| **AC-03** | **Strict Application State Machine**: Invalid transitions (e.g., `SUBMITTED -> APPROVED`, `AWAITING_APPROVAL -> INTERVIEW`, `OFFER -> WITHDRAWN`) are rejected with `domain.ErrInvalidStateTransition`. | `tests/concurrency_idempotency_test.go` (`TestStrictStateTransitionRejection`, `TestTerminalStatesCannotTransition`) | Verified |
| **AC-04** | **2nd-Year / 2029 Cohort & Prompt Injection Safety**: Eligibility evaluation accepts eligible 2nd-year (2029) profiles, rejects 3rd-year/grad/2028-only roles, and ignores prompt injection payloads embedded in job descriptions. | `tests/evaluation_benchmark_test.go`, `internal/evaluation/evaluation_test.go`, `internal/evaluation/llm/extractor_test.go` | Verified |

---

## 2. Concurrency, Idempotency & Reliability

| ID | Criterion | Verification Method | Status |
|---|---|---|---|
| **AC-05** | **Duplicate Job Deduplication**: Concurrent ATS scans of identical postings (by canonical URL or source + external ID) converge on a single job record and enqueue assessment at most once for unchanged content. | `tests/concurrency_idempotency_test.go` (`TestDuplicateJobDeduplicationAndConcurrentScans`), `internal/discovery/discovery_test.go` | Verified |
| **AC-06** | **Application Creation Idempotency**: Concurrent `PrepareApplicationWithQuestions` calls for the same `(candidate_id, job_id)` pair result in at most one application row in storage. | `tests/concurrency_idempotency_test.go` (`TestConcurrentApplicationCreationIdempotency`), `internal/preparation/preparation_test.go` | Verified |
| **AC-07** | **Concurrent Approval & Daily Quota Guards**: Concurrent `Approve` calls on the same application permit exactly one approval, one `submission_authorization`, and one browser task; concurrent approvals across distinct applications enforce `max_daily_applications`. | `tests/concurrency_idempotency_test.go` (`TestConcurrentApplicationApprovalGuard`, `TestConcurrentDailyQuotaGuard`) | Verified |
| **AC-08** | **Browser Worker Zero-Bypass & Isolation**: Playwright worker runs in isolated `browser.newContext()` per task, rejects expired/unauthenticated tasks, blocks off-domain redirects, and halts with `NEEDS_INTERVENTION` on CAPTCHA or unknown required fields. | `browser-worker/tests/playwrightFixtures.test.ts`, `browser-worker/tests/domainValidator.test.ts`, `tests/browser_fixtures_test.go` | Verified |

---

## 3. Security & Confidentiality

| ID | Criterion | Verification Method | Status |
|---|---|---|---|
| **AC-09** | **No Sensitive Field Serialization**: `User.PasswordHash`, `AuthSession.TokenHash`, `ResumeVersion.StoragePath`, and `SubmissionAuthorization.TokenHash` carry `json:"-"` and never appear in JSON payloads. | `tests/domain_invariants_test.go` (`TestSensitiveFieldsNeverSerializeToJSON`) | Verified |
| **AC-10** | **Authenticated API & Session Hygiene**: All `/api/v1/*` routes (except `POST /api/v1/auth/login`) require valid session auth; tokens use 32-byte CSPRNG, SHA-256 storage, `HttpOnly`, and `SameSite=Lax`. | `internal/auth/auth_test.go`, `internal/httpapi/httpapi_test.go` | Verified |
| **AC-11** | **Safe Resume Upload & Private Download**: Uploads enforce `http.MaxBytesReader`, `%PDF-` magic-byte validation, filename sanitization, and `0700`/`0600` private storage; downloads enforce canonical path containment and `nosniff`. | `internal/httpapi/handlers_resumes.go`, `internal/httpapi/httpapi_test.go` | Verified |
| **AC-12** | **Browser Worker IPC Authentication**: `POST /v1/tasks/execute` requires `X-Worker-Auth` and HMAC-SHA256 `X-Worker-Signature` within a 300s timestamp window. | `browser-worker/tests/serverAuthAndLogger.test.ts`, `internal/platform/platform_test.go` | Verified |

---

## 4. Build, Lint & Suite Gates

| Gate | Command | Pass Condition |
|---|---|---|
| Formatting | `gofmt -l .` | Empty output |
| Static Analysis | `go vet ./...` | Exit code 0 |
| Go Test Suite (Race) | `go test -race -count=1 ./...` | All packages pass without data races |
| Integration & Concurrency Suite | `go test -race -count=1 ./tests/...` | All tests in `tests/` pass |
| Browser Worker Suite | `cd browser-worker && npm test` | Vitest suite passes |
| Web Frontend Suite | `cd web && npm test` | Vitest suite passes |

---

## 5. Multi-Tenant SaaS & Resume Intelligence (Milestone 1+)

| ID | Criterion | Verification Method | Status |
|---|---|---|---|
| **AC-13** | **Strict Multi-Tenant Data & IDOR Isolation**: Separate authenticated users cannot read, modify, or delete each other's profiles, preferences, skills/facts, resumes, assessments, or applications (`403`/`404`). Client-supplied `X-Tenant-ID` / `tenant_id` overrides are ignored. | `tests/multi_tenant_isolation_test.go` (`TestMultiTenantUserIsolationAcrossAPI`, `TestApplicationServiceCrossTenantIDOR`) | Verified |
| **AC-14** | **Private Object Storage & PDF/DOCX Upload Validation**: Resume uploads enforce size caps, `%PDF-` magic-byte checks, OOXML ZIP (`[Content_Types].xml`, `word/document.xml`) validation, and private storage with zero public URLs. | `testdata/resumes/`, `tests/multi_tenant_isolation_test.go` (`TestResumeFixturesManifestAndValidation`) | Verified |
| **AC-15** | **AI Extraction `PENDING_CONFIRMATION` Gating & Prompt Injection Safety**: AI-extracted skills, projects, education, and experience enter as `PENDING_CONFIRMATION` and cannot be used as verified facts until confirmed; embedded prompt injections in resumes are neutralized. | `testdata/resumes/prompt_injection_resume.txt`, `testdata/resumes/ambiguous_skills_resume.json` | Verified |
