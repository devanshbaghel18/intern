# InternPilot — Security Audit Checklist

This checklist governs independent security review (`reviewer` / T7) and QA security verification (`testing` / T6) across all InternPilot services (`cmd/api`, `cmd/worker`, `internal/*`, `browser-worker/`, `web/`, `deploy/`).

Every check maps directly to `docs/architecture/SECURITY.md`, `docs/architecture/DECISIONS.md`, `docs/security/THREAT_MODEL.md`, and `internal/domain`.

---

## 1. Authentication (`auth`)
- [ ] Passwords hashed exclusively with `argon2id` or `bcrypt` (cost >= 12); plaintext passwords never stored or logged.
- [ ] `User.PasswordHash` carries `json:"-"` and is omitted from all API responses.
- [ ] Every `/api/v1/*` route requires authentication except `POST /api/v1/auth/login` (plus `/healthz` and `/readyz`).
- [ ] Failed logins return uniform generic error envelopes without user-enumeration timing or message leaks.
- [ ] `POST /api/v1/auth/logout` revokes the active session in `auth_sessions` (`revoked_at = now()`).

## 2. Authorization (`authz`)
- [ ] Authenticated requests enforce ownership (`user_id` / `candidate_id` scoping) on profiles, facts, resumes, applications, and events.
- [ ] **LLM Authorization Isolation (ADR-005)**: LLMs and `browser-worker` NEVER generate `submission_authorizations`; only `internal/application` may mint tokens after deterministic policy checks or explicit user `approve`.
- [ ] `submission_authorizations` tokens are single-use (`MarkAuthorizationUsed`), time-bounded (`expires_at`), revocable (`revoked_at`), and stored hashed (`token_hash`).
- [ ] Strict state transitions enforced via `domain.CanTransitionApplication`; invalid jumps return `domain.ErrInvalidStateTransition`.
- [ ] `AUTO` mode refuses execution if `applications_paused == true`, daily cap reached, `eligibility_outcome != PASS`, `match_score < min_relevance_score`, or any required answer lacks `KNOWN`/`APPROVED`.

## 3. File Upload Security
- [ ] Resume uploads (`POST /api/v1/resumes`) enforce a hard body/file size limit (e.g., `http.MaxBytesReader` at 10 MiB).
- [ ] Magic-byte verification confirms `%PDF-` header (never trusting `Content-Type` or `.pdf` extension alone).
- [ ] Uploaded filenames are sanitized with `filepath.Base` and stripped of path separators, null bytes, and control characters.
- [ ] Uploaded files are hashed (`sha256_hash`) and never executed or parsed with unsafe shell commands.

## 4. Resume Confidentiality
- [ ] Resumes are stored on private disk (`RESUME_STORAGE_DIR`) outside `web/` static serving with `0700` directory / `0600` file permissions.
- [ ] `ResumeVersion.StoragePath` uses `json:"-"` and never appears in REST JSON payloads, error details, or logs.
- [ ] Downloads occur only via authenticated `GET /api/v1/resumes/{id}/download` with `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, and canonical path-prefix containment checks (preventing directory traversal).
- [ ] Original uploaded PDFs are immutable; tailoring never overwrites an existing `resume_versions` file.

## 5. SQL Injection Prevention (`SQLi`)
- [ ] All PostgreSQL queries via `pgx/v5` use parameterized placeholders (`$1`, `$2`, ...); zero string concatenation of user input into SQL.
- [ ] Dynamic `sort` (`match_score`, `posting_date`, `stipend`) and `order` (`asc`, `desc`) parameters in `GET /api/v1/jobs` map through strict allowlist dictionaries before query construction.
- [ ] `LIKE`/`ILIKE` search patterns (`q`) escape wildcard characters (`%`, `_`, `\`) safely.

## 6. Server-Side Request Forgery (`SSRF`)
- [ ] Discovery adapters and `browser-worker` reject non-`https://` URLs in production (`http://` allowed only when `ALLOW_LOCAL_TEST_FIXTURES=true` in test mode).
- [ ] Non-web schemes (`file://`, `javascript:`, `data:`, `gopher://`) are unconditionally rejected.
- [ ] DNS/IP resolution checks block loopback (`127.0.0.0/8`, `::1`), RFC1918 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), link-local / cloud metadata (`169.254.0.0/16`, `fe80::/10`), and CGNAT (`100.64.0.0/10`) prior to connection and across every HTTP redirect (`testdata/browser-fixtures/` `/local-ssrf-redirect`).
- [ ] Discovery HTTP clients disable blind infinite redirects and cap response body sizes.

## 7. Session Handling
- [ ] Session tokens use >= 32 bytes from `crypto/rand` (CSPRNG) and are persisted solely as SHA-256 `token_hash` in `auth_sessions`.
- [ ] `AuthSession.TokenHash` has `json:"-"`.
- [ ] Session lookup rejects rows where `revoked_at IS NOT NULL` or `expires_at <= now()`.
- [ ] Session cookies set `HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` when served over HTTPS.

## 8. Browser Isolation (`browser-worker`)
- [ ] `browser-worker` runs as a separate unprivileged Node.js/Playwright process/container (`--disable-dev-shm-usage`, isolated `browser.newContext()` per task, context closed in `finally`).
- [ ] `POST /v1/tasks/execute` rejects requests missing valid `X-Worker-Auth` or HMAC-SHA256 `X-Worker-Signature` + fresh timestamp.
- [ ] Tasks with expired `expires_at` fail immediately with `INVALID_TASK` / `EXPIRED`.
- [ ] **Zero-Bypass Policy**: Any detected CAPTCHA, MFA, login wall, anti-bot challenge, or `UNKNOWN`/`SENSITIVE`/`LEGAL`/`MANUAL` required field immediately halts execution and returns `NEEDS_INTERVENTION` without submitting.
- [ ] Untrusted DOM strings and job descriptions are never `eval()`'d or interpolated into shell commands.

## 9. Domain Validation
- [ ] `DomainValidator` validates `official_application_url` against `allowed_domains` (`boards.greenhouse.io`, `job-boards.greenhouse.io`, `jobs.lever.co`, `jobs.ashbyhq.com`, or verified company domain) before navigation.
- [ ] Every browser navigation and HTTP redirect target is checked against `allowed_domains`; off-domain redirects (`/unexpected-redirect`) immediately abort with `NEEDS_INTERVENTION` (`UNEXPECTED_REDIRECT`).
- [ ] `ALLOW_LOCAL_TEST_FIXTURES` defaults to `false` and is never enabled in production compose/deployment configs.

## 10. Secrets Management
- [ ] Zero real API keys, DB passwords, HMAC secrets, or private keys committed in Git (`git diff`, `.env.example` uses placeholders only).
- [ ] Separate secrets for session signing/auth, `browser-worker` IPC auth, and LLM provider APIs.
- [ ] `submission_authorizations.token` is transmitted only to `browser-worker` over authenticated IPC and never persisted in plaintext in PostgreSQL or returned to `web/`.

## 11. Logging Hygiene
- [ ] Structured logs (`slog` / JSON) and `audit_logs.details` explicitly redact `Authorization`, `Cookie`, `X-Worker-Auth`, `X-Worker-Signature`, passwords, session tokens, API keys, and `submission_authorization` tokens.
- [ ] Raw resume PDF bytes and full `extracted_text` PII are never written to application logs.
- [ ] `X-Request-ID` is propagated consistently for traceability without leaking stack traces or SQL internals in HTTP error responses.

## 12. Cross-Site Request Forgery (`CSRF`)
- [ ] Session cookies use `SameSite=Lax` (blocking cross-site `POST`/`PUT`/`DELETE` cookie transmission).
- [ ] State-changing endpoints (`POST`/`PUT`/`DELETE`) require JSON `Content-Type: application/json` (or `multipart/form-data` for resume upload) plus CORS origin allowlisting (never wildcard `*` with `Allow-Credentials: true`).
- [ ] If cookie auth is used by the browser SPA, verify custom header or CSRF token enforcement on state-changing routes.

## 13. Rate Limiting
- [ ] `POST /api/v1/auth/login` enforces strict per-IP and per-account rate limiting (`429 Too Many Requests` / `domain.ErrRateLimited`).
- [ ] Mutation endpoints (`/approve`, `/scan`, `/resumes`, `/reassess`) enforce per-session/IP rate limits to prevent abuse and LLM/worker exhaustion.
- [ ] `max_daily_applications` acts as a hard server-side submission quota cap.

## 14. Dependency Vulnerabilities & Container Hygiene
- [ ] Go dependencies checked with `govulncheck ./...` (no unpatched high/critical CVEs).
- [ ] Node.js dependencies in `browser-worker/` and `web/` checked with `npm audit --audit-level=high` and pinned via lockfiles (`package-lock.json`).
- [ ] Dockerfiles use pinned official base images (Debian-based `mcr.microsoft.com/playwright` for Chromium, minimal non-root runtime user for Go API/worker).
