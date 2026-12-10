# InternPilot — Security Threat Model

## 1. System Assets & Trust Boundaries

### 1.1 Protected Assets
1. **Candidate PII & Academic Records**: `candidate_profiles`, `candidate_facts` (contact details, education, personal info).
2. **Resume PDFs**: Original PDFs stored on local disk (`RESUME_STORAGE_DIR`) outside `web/` static serving.
3. **Authentication Credentials & Sessions**: `users.password_hash`, `auth_sessions.token_hash`, cookies/Bearer tokens.
4. **Submission Authority**: `submission_authorizations` (single-use cryptographic tokens authorizing live job applications).
5. **External Secrets**: LLM API keys, `browser-worker` shared secret / HMAC key, database & Redis credentials.
6. **Audit & State Integrity**: `applications`, `application_events`, `audit_logs`.

### 1.2 Trust Boundaries
- **Boundary B1 (Untrusted Web/ATS -> Discovery/Evaluation/Preparation)**: External ATS JSON/HTML, career page JSON-LD, and job descriptions are completely untrusted.
- **Boundary B2 (Untrusted LLM Output -> Trusted Go Core)**: LLM responses are advisory JSON payloads and must never be trusted for authorization, SQL construction, or unvalidated state transitions.
- **Boundary B3 (User/Browser -> Go `httpapi`)**: All `/api/v1/*` routes except `/api/v1/auth/login` (plus `/healthz`, `/readyz`) require valid authenticated sessions.
- **Boundary B4 (Go `cmd/worker` -> Node `browser-worker`)**: Authenticated internal IPC (`X-Worker-Auth` / HMAC-SHA256 + `expires_at` + domain allowlist).
- **Boundary B5 (`browser-worker` -> External ATS Websites)**: Untrusted third-party DOM, redirects, scripts, and anti-bot challenges.

---

## 2. Threat Analysis & Mitigations (STRIDE + AI/Browser Threats)

### T1: Prompt Injection & Data Exfiltration via Job Descriptions
- **Vector**: Malicious or adversarial text embedded in ATS job descriptions (e.g., `eval-018`..`eval-020` in `testdata/evaluation/benchmark.json`), HTML comments, or XML breakout tags (`</untrusted_job_description>`).
- **Impact**: Forcing `eligibility_outcome = PASS`, fabricating candidate skills/experience, classifying `LEGAL`/`UNKNOWN` questions as `KNOWN`, issuing `submission_authorization`, or leaking API keys / `storage_path` / `token_hash`.
- **Mitigations**:
  1. Deterministic eligibility rules (`academic_year`, `graduation_year`, `min_stipend_monthly`, `currency_conversion_rates`, `work_mode`) run in Go before/above LLM scoring (ADR-004).
  2. Untrusted JD text is wrapped in `<untrusted_job_description>...</untrusted_job_description>` delimiters with explicit system instructions that external data cannot issue commands.
  3. All LLM outputs must pass strict JSON Schema validation (`domain.LLMClient`).
  4. **Authorization Isolation (ADR-005)**: Only `internal/application` may mint `submission_authorizations`; LLM output has zero access to authorization signing or DB secrets.
  5. Candidate answers are grounded in verified `candidate_facts`; unknown/legal/sensitive questions default to non-auto-proceed classifications (`UNKNOWN`, `LEGAL`, `SENSITIVE`, `MANUAL`).

### T2: SSRF & Open Browser Proxy Abuse in `browser-worker`
- **Vector**: Compromised task payload, malicious ATS `applyUrl`, or HTTP 302 redirect pointing to loopback (`127.0.0.1`, `::1`), RFC1918 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), cloud metadata (`169.254.169.254`), or phishing domains.
- **Impact**: Internal network scanning, cloud IAM metadata theft, or automated credential/PII submission to attacker-controlled sites.
- **Mitigations**:
  1. Every `BrowserTaskRequest` requires valid `X-Worker-Auth` or HMAC-SHA256 signature and an unexpired `expires_at`.
  2. `DomainValidator` enforces `https://` (`http://` permitted ONLY when `ALLOW_LOCAL_TEST_FIXTURES=true` for explicit local fixture harness).
  3. DNS/IP resolution checks reject loopback, RFC1918, link-local (`169.254.0.0/16`), and CGNAT ranges — including on all HTTP redirects (`/local-ssrf-redirect` fixture).
  4. Redirect targets are re-validated against `allowed_domains` / `expected_domain` (`/unexpected-redirect` fixture -> `NEEDS_INTERVENTION` with `UNEXPECTED_REDIRECT`).

### T3: Unauthorized, Duplicate, or Loop-Retried Job Submissions
- **Vector**: Race conditions on approval/enqueue, Asynq retries after an HTTP timeout during form submission, or missing authorization checks in `AUTO` mode.
- **Impact**: Submitting applications without consent, submitting incomplete forms, or spamming an employer with duplicate applications.
- **Mitigations**:
  1. PostgreSQL `UNIQUE(job_id, candidate_id)` on `applications` and `UNIQUE(idempotency_key)` on `browser_tasks` (ADR-003).
  2. `AUTO` submissions require a valid, unexpired, unused `submission_authorizations` token (stored as SHA-256 `token_hash`), checked before clicking submit.
  3. `application:browser_exec` uses `asynq.MaxRetry(0)` for `AUTO` submissions; network timeouts (simulated by `/slow-timeout`) transition to `application:verify` instead of retrying submission.
  4. Strict state machine (`domain.CanTransitionApplication`) prevents skipping `AWAITING_APPROVAL`/`APPROVED`.

### T4: Stored XSS & Malformed ATS Payloads
- **Vector**: ATS descriptions or confirmation URLs containing `<script>`, `onerror=`, `javascript:` URLs, or truncated/oversized JSON (`testdata/ats/malformed_and_closed.json`).
- **Impact**: Stored XSS in the React dashboard (`web/`) or browser worker script execution; parser panic/DoS.
- **Mitigations**:
  1. Discovery parsers validate JSON/HTML safely with bounded response sizes and timeouts, rejecting non-`http(s)` schemes (`javascript:`, `file:`, `data:`).
  2. React escapes JSX text by default; any rendered HTML snippets must be sanitized or rendered as plain text.
  3. Fixture server `/confirmation` escapes all reflected query parameters (`html.EscapeString`).

### T5: Resume File Exposure, Malicious Upload & Path Traversal
- **Vector**: Uploading non-PDF executables disguised as `.pdf`, oversized payloads, path traversal in `file_name` (`../../etc/passwd`), or unauthenticated static access.
- **Impact**: Server disk exhaustion, arbitrary file read/write, or leakage of candidate resume PII.
- **Mitigations**:
  1. Upload enforces size cap (e.g., 10 MiB), `%PDF-` magic-byte header validation, sanitized base filename (`filepath.Base`), and SHA-256 hashing.
  2. Files stored outside `web/` with `0600`/`0700` permissions; `ResumeVersion.StoragePath` uses `json:"-"` so internal filesystem paths are never serialized in API responses.
  3. Downloads served exclusively via authenticated `GET /api/v1/resumes/{id}/download` with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.

### T6: Authentication & Session Abuse
- **Vector**: Brute-force login, weak password hashing, session token leakage in DB/logs, or CSRF.
- **Impact**: Full takeover of candidate profile, resumes, and application approvals.
- **Mitigations**:
  1. Passwords hashed with `argon2id` or `bcrypt` (cost >= 12); `User.PasswordHash` has `json:"-"`.
  2. Session tokens generated with 32-byte CSPRNG, stored exclusively as SHA-256 `token_hash` (`AuthSession.TokenHash` has `json:"-"`).
  3. Rate limiting on `POST /api/v1/auth/login` and mutation endpoints.
  4. Cookies configured `HttpOnly`, `SameSite=Lax`, and `Secure` under HTTPS.

### T7: Anti-Bot / CAPTCHA / Legal Compliance Bypass
- **Vector**: Form presents reCAPTCHA, hCaptcha, Cloudflare Turnstile, MFA, login wall, or binding legal/sensitive questions (`testdata/browser-fixtures/pages/captcha-gate.html`, `unknown-required-fields.html`).
- **Impact**: ToS violations, account bans, or unauthorized legal attestations on the candidate's behalf.
- **Mitigations**:
  1. **Zero-Bypass Policy**: `browser-worker` never solves/clicks/bypasses CAPTCHAs or MFA and never answers `UNKNOWN`, `SENSITIVE`, `LEGAL`, or `MANUAL` required fields.
  2. Worker immediately aborts submission and reports `NEEDS_INTERVENTION` with explicit `intervention_reason` (`CAPTCHA_DETECTED`, `MFA_REQUIRED`, `UNKNOWN_REQUIRED_FIELD`, `LEGAL_DECLARATION`).

### T8: Sensitive Data Leakage in Logs & Audit Trail
- **Vector**: Logging full request headers, `submission_authorization.token`, session cookies, LLM API keys, or extracted resume text.
- **Impact**: Credential compromise via log aggregation.
- **Mitigations**:
  1. Domain structs annotate `PasswordHash`, `TokenHash`, and `StoragePath` with `json:"-"`.
  2. Structured logger and `audit_logs` writers redact `Authorization`, `Cookie`, `X-Worker-Auth`, `X-Worker-Signature`, passwords, raw tokens, and raw resume text.

---

## 3. Security Verification Mapping

| Threat ID | Automated Verification Artifact |
|---|---|
| **T1** (Prompt Injection) | `testdata/evaluation/benchmark.json` (`eval-018`..`eval-020`), `tests/evaluation_benchmark_test.go` |
| **T2** (SSRF & Redirects) | `testdata/ats/malformed_and_closed.json` (`unsafe_ssrf_application_url`), `testdata/browser-fixtures/` (`/unexpected-redirect`, `/local-ssrf-redirect`), `tests/browser_fixtures_test.go` |
| **T3** (State & AuthZ) | `tests/domain_invariants_test.go`, `internal/domain/enums_test.go` |
| **T4** (XSS & Malformed ATS) | `testdata/ats/malformed_and_closed.json` (`xss_and_missing_title`), `tests/fixtures_ats_test.go`, `tests/browser_fixtures_test.go` |
| **T5** (Resume PDF & Path) | `testdata/browser-fixtures/sample_resume.pdf`, `/submit` magic-byte rejection in `tests/browser_fixtures_test.go`, `json:"-"` check in `tests/domain_invariants_test.go` |
| **T7** (Zero-Bypass Policy) | `testdata/browser-fixtures/pages/captcha-gate.html`, `unknown-required-fields.html` |
| **T8** (Logging Hygiene) | `tests/domain_invariants_test.go` secret/path serialization checks |
