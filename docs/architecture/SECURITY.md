# InternPilot — Security & Multi-Tenant Privacy Architecture

## 1. Threat Model & Trust Boundaries
- **Untrusted Inputs**: Company career pages, ATS job descriptions, HTML/JSON-LD payloads, uploaded PDF/DOCX files and metadata, LLM outputs, browser DOM content, and client-supplied tenant/resource IDs.
- **Trusted Core**: Authenticated user session (`UserID` + `TenantID` resolved server-side) -> Go `httpapi` -> `auth` / `application` -> PostgreSQL (with `tenant_id` enforcement + Row-Level Security).
- **Isolated Execution**: `browser-worker` runs with isolated per-user/per-task browser contexts, explicit per-task domain allowlists, and short-lived HMAC-signed/authenticated task payloads.

## 2. Multi-Tenant Authentication & Isolation
- Multi-user authentication: `POST /api/v1/auth/register`, `POST /api/v1/auth/login`, `POST /api/v1/auth/verify-email`, `POST /api/v1/auth/forgot-password`, `POST /api/v1/auth/reset-password`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/me`.
- Passwords hashed with `argon2id` or `bcrypt` (cost >= 12); session tokens, email verification tokens, and password reset tokens are 32-byte CSPRNG values stored only as SHA-256 hashes.
- Every registered user receives a personal `tenant` and `tenant_membership` (`owner`).
- Every authenticated request resolves `(UserID, TenantID)` from the server-side session; client-supplied `tenant_id` headers or query parameters are never trusted without membership verification.
- Every tenant-owned query filters by `tenant_id` and PostgreSQL Row-Level Security (`app.current_tenant_id`) provides defense-in-depth against IDOR.
- Per-IP and per-session rate limiting middleware protects registration, login, verification, password reset, and mutation endpoints.
- Secure cookie / Bearer header handling (`HttpOnly`, `SameSite=Lax`, `Secure` when HTTPS).

## 3. Data Separation (Global vs Tenant-Isolated)
- **Global Shared Tables**: `companies`, `job_sources`, `jobs`.
- **Tenant-Isolated Tables**: `candidate_profiles`, `preferences`, `candidate_facts`, `candidate_skills`, `candidate_projects`, `candidate_education`, `candidate_experience`, `resume_documents`, `resume_versions`, `resume_extractions`, `job_assessments`, `applications`, `application_answers`, `application_events`, `browser_tasks`, `external_account_connections`, `submission_authorizations`, `audit_logs`.

## 4. Prompt Injection & AI Safety
- Both external job descriptions (`<untrusted_job_description>`) and uploaded resume text (`<untrusted_resume_text>`) are wrapped in strict data delimiters with system instructions prohibiting instruction override or fact fabrication.
- All LLM responses MUST pass strict JSON Schema validation; invalid responses are rejected/retried within bounds.
- AI-extracted skills and facts enter as `PENDING_CONFIRMATION` and MUST NOT be used in applications until confirmed by the user.
- Do not infer sensitive personal attributes (religion, race, health, sexual orientation).
- Do not use user resumes to train third-party models without explicit informed consent.

## 5. Browser Worker Isolation & SSRF Protection
- `browser-worker` creates a fresh, isolated Playwright `BrowserContext` per task (never sharing cookies, localStorage, or login sessions across users).
- External recruitment credentials (if connected) must never be stored in plaintext.
- Every task requires:
  1. Valid shared-secret HMAC signature or internal service bearer token (`X-Worker-Auth`).
  2. Unexpired `expires_at` timestamp and verified `tenant_id`.
  3. Valid `https://` URL (http allowed only for explicit local fixture test mode `ALLOW_LOCAL_TEST_FIXTURES=true`).
  4. DNS/IP resolution check blocking loopback (`127.0.0.0/8`, `::1`), RFC1918 private ranges, link-local metadata endpoints (`169.254.0.0/16`), and CGNAT.
  5. Redirect validation against `expected_domain` and approved ATS domains.
- **Zero-Bypass Policy**: Never solve/bypass CAPTCHAs, MFA, logins, anti-bot walls, or unknown legal checkboxes. Immediately transition to `NEEDS_HUMAN_INTERVENTION`.

## 6. Private Object Storage, Logging Hygiene & GDPR/Privacy Controls
- Resumes (PDF/DOCX) are stored in private object storage (MinIO in dev, private S3-compatible bucket in prod), never exposed via public URLs, and accessed only via authenticated backend proxy or short-lived signed URLs after tenant ownership verification.
- Upload checks: max file size (10 MiB), magic-byte + MIME verification (`%PDF-` for PDF; ZIP/OOXML structure for DOCX), sanitized filename.
- Users can export their personal data (`GET /api/v1/account/export`) and delete their account and all tenant-owned data (`DELETE /api/v1/account`).
- Structured logs and `audit_logs` MUST NEVER contain passwords, session tokens, API keys, authorization tokens, or raw resume contents.
