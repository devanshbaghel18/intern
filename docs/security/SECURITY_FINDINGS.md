# InternPilot — Independent Security & Reliability Audit Findings

**Audit Target:** Integrated codebase on `main` (verified in `.worktrees/testing`)  
**Reference Baselines:** `docs/security/AUDIT_CHECKLIST.md`, `docs/security/THREAT_MODEL.md`, `docs/architecture/SECURITY.md`  
**Audit Date:** 2026-12-11  

---

## 1. Executive Summary

An independent code-level security and reliability audit was conducted across `internal/auth`, `internal/httpapi`, `internal/application`, `internal/discovery`, `internal/platform`, `internal/store`, and `browser-worker/src/`.

Core security boundaries—password hashing (`bcrypt` cost 12), CSPRNG session tokens stored as SHA-256 hashes, `json:"-"` redaction on sensitive struct fields, strict application state machine enforcement, LLM authorization isolation, PDF magic-byte/size/path-containment checks, and `browser-worker` HMAC IPC auth + `DomainValidator`—are **implemented and verified**.

Three actionable findings were identified for hardening prior to untrusted/public network exposure (1 Medium, 2 Low/Informational).

---

## 2. Verified Controls

| Control Area | Implementation Verified | File(s) |
|---|---|---|
| **Authentication** | `bcrypt` cost >= 12; 32-byte `crypto/rand` tokens hashed via SHA-256; `HttpOnly` + `SameSite=Lax` cookies; login rate limiting | `internal/auth/service.go`, `internal/auth/ratelimit.go`, `internal/httpapi/router.go` |
| **Authorization & ADR-005** | `internal/application.Service` exclusively mints `SubmissionAuthorization` tokens; `domain.CanTransitionApplication` rejects invalid jumps | `internal/application/service.go`, `internal/domain/enums.go` |
| **File Upload & Confidentiality** | `http.MaxBytesReader` + `io.LimitReader`; `%PDF-` magic-byte check; `sanitizeFilename`; `0700`/`0600` private storage; `StoragePath` `json:"-"` | `internal/httpapi/handlers_resumes.go`, `internal/domain/models.go` |
| **Browser Worker IPC & Isolation** | `X-Worker-Auth` + HMAC-SHA256 `X-Worker-Signature` with 300s skew window; 2 MiB body cap; isolated `browser.newContext()` per task; `DomainValidator` | `browser-worker/src/server.ts`, `browser-worker/src/domainValidator.ts`, `internal/platform/browser_client.go` |
| **Config & Secret Hygiene** | `Config.LogValue()` redacts `DatabaseURL`, `AuthBootstrapPassword`, `LLMAPIKey`, `BrowserWorkerSecret` | `internal/config/config.go` |

---

## 3. Audit Findings

### [FINDING-SEC-01] Medium — Discovery HTTP Client Lacks Outbound SSRF IP/Redirect Guard
- **Location:** `internal/discovery/adapters/http.go` (`NewHTTPClient`, `fetchBytes`)
- **Observation:** `NewHTTPClient` returns `&http.Client{Timeout: timeout}` without a custom `net.Dialer` / `Control` check or `CheckRedirect` policy. While `browser-worker/src/domainValidator.ts` enforces scheme, domain allowlist, and private/loopback/link-local IP blocking before navigation and redirects, the Go discovery adapter HTTP client relies only on default Go `http.Client` redirect behavior.
- **Risk:** If a company `careers_url` or an external ATS endpoint returns an HTTP `301`/`302` redirect to `http://169.254.169.254/` or `http://127.0.0.1:...`, the discovery poller could follow the redirect internally.
- **Recommendation:** Add a `CheckRedirect` hook and a `net.Dialer` `Control` function in `internal/discovery/adapters/http.go` that rejects non-`https://` targets (unless `ALLOW_LOCAL_TEST_FIXTURES=true`) and blocks loopback, RFC1918, link-local (`169.254.0.0/16`), and CGNAT (`100.64.0.0/10`) IP addresses.

### [FINDING-SEC-02] Low — Cookie-Authenticated Browser SPA Should Enforce Explicit CSRF Header or Token
- **Location:** `internal/auth/service.go`, `internal/httpapi/router.go`
- **Observation:** Session cookies use `SameSite=Lax` and CORS is restricted via `CORSMiddleware(deps.Config.CORSOrigins)`. While `SameSite=Lax` mitigates cross-site `POST`/`PUT`/`DELETE` in modern browsers, defense-in-depth recommends requiring a custom header (e.g., `X-Requested-With` or double-submit CSRF token) on state-changing cookie-authenticated requests.
- **Recommendation:** Enforce a custom request header check (or CSRF token) when authentication is supplied via cookie rather than `Authorization: Bearer`.

### [FINDING-REL-01] Low / Informational — Concurrent `PrepareApplicationWithQuestions` Can Surface `ErrConflict`
- **Location:** `internal/preparation/service.go` (`PrepareApplicationWithQuestions`), verified by `tests/concurrency_idempotency_test.go`
- **Observation:** Under simultaneous `PrepareApplicationWithQuestions` calls for the same `(candidate_id, job_id)` before any row exists, one caller creates the application while a racing caller can receive `domain.ErrConflict` from `CreateApplication` rather than transparently re-reading the newly created application. Data integrity is preserved (only 1 application row is created), but the racing caller sees an error.
- **Recommendation:** Catch `domain.ErrConflict` on `CreateApplication` in `PrepareApplicationWithQuestions` and fall back to `GetApplicationByCandidateJob` so concurrent preparation is idempotent for all callers.
