# InternPilot — Test Report

**Scope:** Integrated codebase on `main` + `agent/testing` verification additions (`tests/concurrency_idempotency_test.go`).  
**Date:** 2026-12-11  

---

## 1. Go Full Suite (`go test -race -count=1 ./...`)

Executed across all Go packages in the integrated workspace with the race detector enabled and test caching disabled (`-count=1`):

| Package | Result | Notes |
|---|---|---|
| `github.com/devansh/internpilot/cmd/api` | **PASS** | HTTP server bootstrap & health tests |
| `github.com/devansh/internpilot/cmd/worker` | `[no test files]` | Entrypoint wiring |
| `github.com/devansh/internpilot/db/migrations` | `[no test files]` | Embedded SQL migrations |
| `github.com/devansh/internpilot/internal/application` | **PASS** | State machine, `Approve`, `AuthorizeAuto`, `Reject`, `HandleBrowserResult` |
| `github.com/devansh/internpilot/internal/auth` | **PASS** | Bcrypt cost >= 12, CSPRNG session tokens, rate limiter |
| `github.com/devansh/internpilot/internal/config` | **PASS** | Env parsing and secret redaction (`LogValue`) |
| `github.com/devansh/internpilot/internal/discovery` | **PASS** | Scheduler, scanning, deduplication |
| `github.com/devansh/internpilot/internal/discovery/adapters` | **PASS** | Greenhouse, Lever, Ashby, Generic JSON-LD adapters |
| `github.com/devansh/internpilot/internal/discovery/normalization` | **PASS** | Job normalization and canonicalization |
| `github.com/devansh/internpilot/internal/evaluation` | **PASS** | Eligibility, scoring, and LLM extraction |
| `github.com/devansh/internpilot/internal/httpapi` | **PASS** | Auth, profile, resumes, companies, jobs, applications, control |
| `github.com/devansh/internpilot/internal/platform` | **PASS** | Browser client HMAC signing, LLM client, logger |
| `github.com/devansh/internpilot/internal/preparation` | **PASS** | Answer classification, fact grounding, resume selection |
| `github.com/devansh/internpilot/internal/store` | **PASS** | Store unit tests (`store_integration_test.go` skips without `TEST_DATABASE_URL`) |
| `github.com/devansh/internpilot/internal/tasks` | **PASS** | Asynq task payloads and worker handlers |
| `github.com/devansh/internpilot/tests` | **PASS** | ATS fixtures, evaluation benchmark, domain invariants, browser fixtures, concurrency & idempotency |

---

## 2. `tests/` Package Breakdown (`go test -race -v -count=1 ./tests/...`)

All 16 top-level tests (and all subtests) passed in `2.075s`:

- **Browser Fixtures (`tests/browser_fixtures_test.go`)**:
  - `TestBrowserFixturePagesAndHealth` — PASS
  - `TestBrowserFixtureRedirectsAndTimeout` — PASS
  - `TestBrowserFixtureSubmitPDFAndConfirmationXSSGuard` — PASS
- **Concurrency & Idempotency (`tests/concurrency_idempotency_test.go`)**:
  - `TestDuplicateJobDeduplicationAndConcurrentScans` — PASS (8 concurrent scans of identical Greenhouse payloads converge on 1 job record)
  - `TestConcurrentApplicationCreationIdempotency` — PASS (10 concurrent `PrepareApplicationWithQuestions` calls converge on 1 application record)
  - `TestConcurrentApplicationApprovalGuard` — PASS (12 concurrent `Approve` calls yield 1 approval, 11 `ErrInvalidStateTransition`, 1 `SubmissionAuthorization`, and 1 `BrowserTask`)
  - `TestConcurrentDailyQuotaGuard` — PASS (4 concurrent approvals under `max_daily_applications=1` yield 1 approved and 3 `ErrPolicyBlocked`)
  - `TestStrictStateTransitionRejection` (6 subtests) — PASS
- **Domain Invariants (`tests/domain_invariants_test.go`)**:
  - `TestTerminalStatesCannotTransition` — PASS
  - `TestSensitiveFieldsNeverSerializeToJSON` — PASS
  - `TestPreferencesMinStipendIsNullable` — PASS
- **Evaluation Benchmark (`tests/evaluation_benchmark_test.go`)**:
  - `TestEvaluationBenchmarkDataset` — PASS
- **ATS Fixtures (`tests/fixtures_ats_test.go`)**:
  - `TestATSGreenhouseFixture`, `TestATSLeverFixture`, `TestATSAshbyFixture`, `TestATSGenericCareersJSONLDFixture`, `TestATSMalformedAndClosedFixture` — PASS

---

## 3. Static Analysis & Formatting

- `gofmt -l tests/`: clean (no unformatted files).
- `go vet ./...`: passed with exit code 0.
- Note on PostgreSQL live integration tests: `internal/store/store_integration_test.go` requires a live PostgreSQL instance via `TEST_DATABASE_URL` and is executed in CI/integration environments where PostgreSQL is provisioned.
