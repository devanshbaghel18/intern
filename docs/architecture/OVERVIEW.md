# InternPilot — System Architecture Overview

## 1. System Purpose
InternPilot is a **multi-user SaaS AI-powered internship discovery, eligibility evaluation, resume extraction, application preparation, and policy-controlled browser execution platform**.

Every independent user registers an account, receives an isolated personal tenant workspace, uploads their resume (PDF/DOCX), reviews and confirms AI-extracted qualifications, configures personal preferences, and receives personalized job evaluations and application materials against a shared global job database.

Correctness, tenant isolation, privacy, and safety take precedence over application volume:
- Every tenant-owned record is strictly isolated by `tenant_id` (enforced in backend queries and PostgreSQL RLS).
- Unconfirmed AI-extracted facts (`PENDING_CONFIRMATION`) are never treated as verified candidate facts.
- Unknown eligibility conditions never silently pass.
- Candidate qualifications, metrics, and work history are never fabricated.
- LLMs can extract, score, and draft materials, **never** authorize application submission.
- Browser automation runs in isolated per-user contexts and stops on CAPTCHA, MFA, unknown required fields, unexpected redirects, or missing submission authorization.

## 2. High-Level Topology

InternPilot uses a **modular monolith** in Go plus a **separately executable browser worker** in TypeScript/Playwright and a React SPA dashboard:

```
┌──────────────────────────────────────────────────────────────────────┐
│                         React + Vite Dashboard                       │
│                             (web/ :5173)                             │
└──────────────────────────────────┬───────────────────────────────────┘
                                   │ HTTPS / REST + Session/Bearer Auth
                                   ▼
┌──────────────────────────────────────────────────────────────────────┐
│                     Go Modular Monolith API Server                   │
│                           (cmd/api :8080)                            │
│  ┌───────────┐ ┌─────────────┐ ┌──────────────┐ ┌─────────────────┐  │
│  │  httpapi  │ │    auth     │ │ application  │ │  store (pgx)    │  │
│  │ (Chi/v5)  │ │ (sessions)  │ │ (state/authz)│ │  (PostgreSQL)   │  │
│  └───────────┘ └─────────────┘ └──────────────┘ └────────┬────────┘  │
└──────────────────────────────────┬───────────────────────┼───────────┘
                                   │ Asynq Enqueue (Redis) │
                                   ▼                       │
┌──────────────────────────────────┐                       │
│   Go Background Worker           │                       │
│   (cmd/worker)                   │                       │
│  ┌───────────┐ ┌──────────────┐  │                       │
│  │ discovery │ │  evaluation  │  ├───────────────────────┘
│  └───────────┘ └──────────────┘  │
│  ┌───────────┐ ┌──────────────┐  │
│  │preparation│ │tasks dispatch│  │
│  └───────────┘ └──────┬───────┘  │
└───────────────────────┼──────────┘
                        │ HTTP/JSON over internal shared-secret IPC (or Redis queue)
                        ▼
┌──────────────────────────────────┐
│  Playwright Browser Worker       │
│  (browser-worker/ :9090)         │
│  - DomainValidator (anti-SSRF)   │
│  - ATS Adapters (GH/Lever/Ashby) │
│  - FormDetector / FieldMapper    │
│  - ResumeUploader / Verifier     │
└──────────────────────────────────┘
```

## 3. Module Boundaries & Ownership

| Package / Directory | Responsibility | Owner (Agy Team) |
|---|---|---|
| `docs/`, `internal/domain/`, `go.mod` | Architecture, contracts, canonical domain models & interfaces | `main` (T1) |
| `db/migrations/`, `internal/store/` | PostgreSQL schema, migrations, pgx repositories & tx manager | `database` (T4) |
| `cmd/`, `internal/config/`, `internal/platform/`, `internal/auth/`, `internal/application/`, `internal/httpapi/`, `internal/tasks/` | Go server, worker, auth, Asynq, state machine, REST API, OpenAPI | `backend` (T2) |
| `internal/discovery/` | ATS connectors (Greenhouse, Lever, Ashby, careers HTML), normalization, dedupe, freshness | `backend` (T2) |
| `internal/evaluation/` | Deterministic eligibility engine, stipend/location/academic rules, LLM extractor, scoring | `database` (T4) — Wave 2 |
| `internal/preparation/`, `prompts/` | Candidate fact repo, resume manager/extractor, answer bank, tailoring & cover letter prompts | `backend` (T2) — Wave 2 |
| `browser-worker/` | Playwright TypeScript automation, ATS form adapters, domain guard, fixture tests | `devops` (T5) — Wave 2 |
| `web/` | React + TypeScript + Vite + Tailwind CSS dashboard | `frontend` (T3) |
| `deploy/`, `.github/workflows/`, `Makefile`, `.env.example` | Docker, Compose, CI/CD, deployment docs | `devops` (T5) |
| `tests/`, `testdata/`, `docs/security/`, `docs/testing/` | Integration, reliability, AI safety, security tests & audit reports | `testing` (T6) |
| Independent code review & security audit | Read-only diff inspection and quality gate | `reviewer` (T7) |
| External API & stack verification | Read-only research reports | `research` (T8) |

## 4. End-to-End Pipeline

1. **Discovery (`discovery`)**: Periodic Asynq scans poll enabled companies (Greenhouse, Lever, Ashby, generic careers HTML/JSON-LD). Raw responses go into `job_sources`.
2. **Normalization & Deduplication (`discovery` + `store`)**: Postings are normalized into `jobs` using a canonical `dedupe_key`. Cross-source postings update `job_sources` and `jobs.last_verified_at` rather than creating duplicates.
3. **Evaluation (`evaluation`)**:
   - Deterministic eligibility rules run first (`PASS`, `FAIL`, `UNKNOWN`, `NEEDS_REVIEW`).
   - LLM extracts structured job requirements from untrusted JD text with prompt-injection guards and strict JSON schema validation.
   - Scoring computes a reproducible 0–100 score (`30 + 25 + 20 + 15 + 10`). Hard eligibility failures still yield `eligibility_outcome = FAIL` and `priority = EXCLUDED`.
4. **Application Preparation (`preparation`)**:
   - Selects best matching uploaded `resume_versions` (never modifying original file).
   - Grounds answers in `candidate_facts` and classifies every field (`KNOWN`, `APPROVED`, `DRAFT`, `UNKNOWN`, `SENSITIVE`, `LEGAL`, `MANUAL`).
   - Creates `applications` record (`PREPARED` or `AWAITING_APPROVAL`) + `application_answers`.
5. **Review & Authorization (`httpapi` + `application`)**:
   - User reviews drafts in dashboard (`web/`) and approves or rejects.
   - `ASSISTED` mode requires explicit user approval before queuing browser execution.
   - `AUTO` mode issues a short-lived single-use `submission_authorizations` token ONLY if all answers are `KNOWN`/`APPROVED`, eligibility is `PASS`, score >= threshold, daily limit not reached, and `applications_paused == false`.
6. **Browser Execution (`browser-worker`)**:
   - Receives signed/authenticated `BrowserTaskRequest` with explicit `expires_at` and domain allowlist.
   - `MONITOR`: inspect/verify posting only.
   - `ASSISTED`: fill approved fields & upload resume, stop before final submit (`PAUSED_ASSISTED`), capture screenshot.
   - `AUTO`: verify `submission_authorization`, execute submission once, verify confirmation page/DOM evidence, never blindly retry on timeout.
7. **Tracking (`httpapi` + `store`)**:
   - Every transition writes an immutable `application_events` row and `audit_logs` entry.
   - User tracks interviews, offers, and rejections in the dashboard.

## 5. Multi-User Personalized Discovery Principles (Milestone 2)

1. **Companies are global**: `companies` and `job_sources` are shared across all tenants.
2. **Published jobs are global**: `jobs` stores one canonical posting per `dedupe_key` with cached global attribute extraction keyed by `description_hash`.
3. **Discovery is shared**: Periodic ATS scans run once globally rather than per user.
4. **Candidate profiles are tenant-specific**: `candidate_profiles`, `candidate_skills`, `candidate_projects`, `candidate_education`, `candidate_experience` belong strictly to one `tenant_id`.
5. **Preferences are tenant-specific**: Minimum stipend, locations, work modes, graduation years, and role preferences are per-tenant.
6. **Assessments are tenant-specific**: `job_assessments` evaluates a global `job_id` independently per `(tenant_id, candidate_id)` with input-version tracking.
7. **Saved & dismissed jobs are tenant-specific**: `user_job_interactions` stores per-tenant save/dismiss/seen state.
8. **Applications are tenant-specific**: `applications`, `application_answers`, and `browser_tasks` are isolated per `tenant_id`.
9. **Independent eligibility per user**: The same job can be `PASS` for User A and `FAIL` or `NEEDS_REVIEW` for User B.
10. **Strict cross-tenant isolation**: No user can access another user's assessment, saved jobs, or application data.
