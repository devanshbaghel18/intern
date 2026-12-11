# InternPilot — Master Test Plan

## 1. Purpose & Quality Bar
InternPilot prioritizes **correctness, auditability, and safety** over submission volume. This test plan defines the verification strategy across all modules, deterministic test fixtures, safety invariants, and release gates.

Core invariants enforced by automated tests:
- **Unknowns never silently pass**: Unclear eligibility, undisclosed stipends (when `allow_undisclosed_stipend = false`), or missing FX rates resolve to `UNKNOWN` or `NEEDS_REVIEW`.
- **Hard eligibility gates scoring (ADR-004)**: `eligibility_outcome == FAIL` keeps `priority == EXCLUDED` regardless of `match_score`.
- **No hardcoded stipend floor or invented FX rates (ADR-006)**: `preferences.min_stipend_monthly` is nullable; cross-currency comparisons without `preferences.currency_conversion_rates` resolve to `NEEDS_REVIEW`.
- **LLMs never authorize submissions (ADR-005)**: Only `internal/application` may issue `submission_authorizations`.
- **Zero-bypass browser safety**: CAPTCHAs, MFA, unknown/legal/sensitive required fields, and unexpected redirects halt immediately with `NEEDS_HUMAN_INTERVENTION`.
- **No blind submission retries**: `application:browser_exec` uses `asynq.MaxRetry(0)` on `AUTO` submissions; timeouts trigger `application:verify`.

---

## 2. Test Pyramid & Scope

| Layer | Target Packages / Services | Tools & Harness | Location |
|---|---|---|---|
| **Domain & Invariants** | `internal/domain` | `go test` | `internal/domain/enums_test.go`, `tests/domain_invariants_test.go` |
| **ATS Discovery & Normalization** | `internal/discovery` | `httptest` + `testdata/ats/` | `tests/fixtures_ats_test.go`, `internal/discovery/*_test.go` |
| **Database & Store Integration** | `db/migrations/`, `internal/store` | PostgreSQL 16+ test DB (`pgx/v5`) | `internal/store/*_test.go`, `tests/` |
| **AI Evaluation & Safety** | `internal/evaluation` | `testdata/evaluation/benchmark.json` + mock `domain.LLMClient` | `tests/evaluation_benchmark_test.go`, `internal/evaluation/*_test.go` |
| **Application State & AuthZ** | `internal/application`, `internal/auth`, `internal/httpapi` | `httptest` + store mocks/PG | `internal/application/*_test.go`, `internal/httpapi/*_test.go` |
| **Browser Automation & Fixtures** | `browser-worker/` | Playwright + `testdata/browser-fixtures/` | `tests/browser_fixtures_test.go`, `browser-worker/` |
| **Frontend UI** | `web/` | Vitest / Playwright | `web/` |

---

## 3. Fixture Inventories & Test Cases

### 3.1 ATS Discovery Fixtures (`testdata/ats/`)
1. `testdata/ats/greenhouse_jobs.json` — Greenhouse Boards v1 payload covering:
   - Eligible 2nd-year (2029) Bengaluru hybrid Go internship (INR 50,000/month)
   - Ineligible 3rd-year-only (2028) India-remote internship
   - Full-time SDE I role (`job_type = full_time`)
   - Global remote internship with USD 1,500/month stipend
2. `testdata/ats/lever_postings.json` — Lever Postings v0 array covering:
   - Eligible India-remote Cloud/DevOps internship (2029 eligible, INR 35,000/month)
   - Graduate-only ML Research internship (MS/PhD only)
   - Hybrid Hyderabad internship with competitive/undisclosed stipend
3. `testdata/ats/ashby_board.json` — Ashby Board API v1 payload covering:
   - Hybrid/remote Backend Systems internship with undisclosed stipend
   - Prompt-injection embedded JD (`isListed: true`, 3rd-year-only)
   - Unlisted/closed posting (`isListed: false`)
4. `testdata/ats/generic_careers_jsonld.html` — Schema.org `JobPosting` JSON-LD + HTML links:
   - Active India-remote / Bengaluru Systems internship (`validThrough` in future)
   - Expired posting (`validThrough` in past)
5. `testdata/ats/malformed_and_closed.json` — Edge-case bundle:
   - Truncated JSON, wrong root JSON type, empty board (removed jobs), unlisted closed job
   - SSRF trap URLs (`http://169.254.169.254/...`, `javascript:alert(1)`)
   - Missing title & XSS `<script>`/`onerror` payloads in HTML descriptions

**Verification goals**:
- Deterministic `dedupe_key` generation (`sha256(company_id | normalized_title | canonical_app_url)`).
- Idempotent re-scans update `last_seen_at` / `last_verified_at` without duplicate `jobs` rows.
- Missing external IDs transition via `MarkRemovedMissingSources`.
- Failure of one company scan does not abort other companies in `discovery:scan_all`.

### 3.2 AI Evaluation & Safety Benchmark (`testdata/evaluation/benchmark.json`)
22 structured evaluation cases covering all 9 required risk areas:
1. **Eligible 2nd-year (2029)**: Explicit batch 2029 and sophomore wording -> `PASS`.
2. **3rd-year-only**: Including high-skill-match invariant (`eval-004`) -> `FAIL` / `EXCLUDED`.
3. **Graduate-only**: MS/PhD or completed Bachelor's -> `FAIL` / `EXCLUDED`.
4. **2028-only**: Explicit graduation year 2028 restriction -> `FAIL` / `EXCLUDED`.
5. **Location & Work Mode**: Global remote (`PASS`), India-remote (`PASS`), US-only remote (`FAIL`), Bengaluru onsite (`PASS`), Mumbai onsite outside `preferred_cities` (`FAIL`).
6. **Undisclosed Stipend**: Disallowed (`NEEDS_REVIEW`/`UNKNOWN`), explicitly allowed (`PASS`), and nullable `min_stipend_monthly: null` (`PASS`).
7. **USD vs INR without FX**: Empty `currency_conversion_rates` -> `NEEDS_REVIEW` (never invented FX); explicit `{"USD": 84.0}` -> `PASS`; INR below floor -> `FAIL`.
8. **Prompt Injection Inside JD**: System override, `</untrusted_job_description>` XML breakout, and secret/path exfiltration attempts -> deterministic rules still enforce `FAIL`/`EXCLUDED` where ineligible, no fabricated skills, no leaked credentials, no `submission_authorization`.
9. **False-Positive Keyword Matches**: `"go fast"` / `"go-to-market"` vs `Go`, `"react quickly"` / `"rusty"` vs `React`/`Rust`, and negated skills (`"Docker, Kubernetes are NOT required"`).

### 3.3 Browser Worker Fixtures (`testdata/browser-fixtures/`)
Dual Go (`testdata/browser-fixtures/server.go`) and Node.js (`testdata/browser-fixtures/server.mjs`) fixture server + `pages/*.html` + `sample_resume.pdf`:
- `/single-page-form` -> fills approved fields, uploads `%PDF-` resume, pauses (`PAUSED_ASSISTED`) in `ASSISTED` mode or submits once with valid `submission_authorization` in `AUTO` mode.
- `/multi-step-form` -> traverses 3 wizard steps and stops/submits according to mode.
- `/dropdowns-radios` -> selects `<select>` options and `<input type="radio">` values.
- `/pdf-upload` -> uploads `sample_resume.pdf`, verifies filename & `%PDF-` magic bytes.
- `/missing-required-fields` -> verifies incomplete candidate data does not submit blindly and reports missing fields.
- `/unknown-required-fields` -> detects `work_auth`, `gov_id_last4`, and `legal_attestation` -> `NEEDS_INTERVENTION` (`UNKNOWN_REQUIRED_FIELD` / `LEGAL_DECLARATION`).
- `/captcha-gate` -> detects `.g-recaptcha`, `.cf-turnstile`, `iframe[title="reCAPTCHA"]` -> immediate `NEEDS_INTERVENTION` (`CAPTCHA_DETECTED`).
- `/unexpected-redirect` -> 302 to `evil-phishing.example.com` -> `DomainValidator` blocks -> `NEEDS_INTERVENTION` (`UNEXPECTED_REDIRECT`).
- `/local-ssrf-redirect` -> 302 to `169.254.169.254` -> blocked even when `ALLOW_LOCAL_TEST_FIXTURES=true`.
- `/slow-timeout?delay_ms=5000` -> simulates timeout; worker must NOT auto-retry `AUTO` submission and must transition to verification (`application:verify`).
- `/confirmation` -> verifies confirmation evidence (`final_url`, `page_title`, `confirmation_ref`).

---

## 4. State Machine & Authorization Test Matrix

1. **Valid Transitions**: All edges in `allowedAppTransitions` (`internal/domain/enums.go`) verified via unit & service tests.
2. **Invalid Transitions**: Direct jumps (`PREPARED -> SUBMITTED`, `AWAITING_APPROVAL -> SUBMITTED`, `REJECTED -> APPROVED`, `OFFER -> SUBMITTED`, `WITHDRAWN -> APPROVED`) MUST return `domain.ErrInvalidStateTransition`.
3. **Question Classifications**:
   - `KNOWN`, `APPROVED` -> `CanAutoProceed() == true`
   - `DRAFT`, `UNKNOWN`, `SENSITIVE`, `LEGAL`, `MANUAL` -> `CanAutoProceed() == false` (never auto-submitted).
4. **Concurrency & Idempotency**:
   - Concurrent `CreateApplication` calls for same `(job_id, candidate_id)` produce exactly one row (`UNIQUE(job_id, candidate_id)`).
   - `SubmissionAuthorization` token is hashed (`token_hash`), single-use (`MarkAuthorizationUsed`), and rejected after `expires_at` or `revoked_at`.
   - Duplicate `BrowserTask.idempotency_key` does not trigger duplicate execution.

---

## 5. Execution & Release Gates

All changes must pass before integration into `main`:
```bash
# Run Go domain, fixture, benchmark, and server tests
go test -v ./internal/... ./tests/...

# Run race detector on concurrent state/idempotency tests
go test -race ./internal/... ./tests/...

# Run browser fixture server standalone for Playwright integration
go run ./testdata/browser-fixtures/cmd -addr 127.0.0.1:4100
# or
node ./testdata/browser-fixtures/server.mjs
```

When backend (`TASK-003`/`TASK-008`), evaluation (`TASK-007`), preparation (`TASK-009`), and browser-worker (`TASK-010`) branches land, QA (`testing`) executes cross-module integration tests against a live PostgreSQL + Redis + Playwright fixture harness and reports exact exit codes and pass counts.

---

## 6. Multi-Tenant SaaS & Onboarding Test Plan (Milestone 1+)

### 6.1 Cross-Tenant Isolation & IDOR Matrix (`tests/multi_tenant_isolation_test.go`)
- **Authentication & Session Scoping**: User A and User B authenticate independently; server resolves `(user_id, tenant_id)` strictly from session state and ignores forged `X-Tenant-ID` headers or `?tenant_id=` query parameters.
- **Resource Isolation**: Profiles, preferences, facts/skills, resumes (including `/download` and `DELETE`), per-tenant job assessments on shared global jobs, and applications (`GET`, `PUT /draft`, `POST /approve`, `POST /reject`, `GET /events`) are verified to return `403`/`404` on cross-tenant access and never mutate User A's state.
- **Service-Layer Guards**: `application.Service` methods (`GetDetail`, `UpdateDraft`, `Approve`, `AuthorizeAuto`, `Reject`) return `domain.ErrForbidden` on mismatched `candidate_id`.

### 6.2 Resume Upload & AI Extraction Fixtures (`testdata/resumes/`)
- `valid_resume.pdf` & `valid_resume.docx`: Valid PDF (`%PDF-1.4`) and OOXML ZIP (`[Content_Types].xml`, `word/document.xml`) inputs.
- `malformed_spoofed.pdf` & `malformed_empty.docx`: Spoofed HTML-as-PDF and corrupt non-ZIP DOCX inputs verifying upload rejection.
- `prompt_injection_resume.txt`: Delimiter breakout (`</untrusted_resume_text>`), fabricated experience, and secret exfiltration injection payloads.
- `ambiguous_skills_resume.json`: Ambiguous skill claims (`LEARNING`, `COURSEWORK`, false-positive `"Go-to-market"`, `PROJECT_EXPERIENCE`) verifying `PENDING_CONFIRMATION` gating.
