# InternPilot — Multi-User SaaS Implementation Roadmap

## Baseline (Already Implemented & Verified)
- Core Go modular monolith (`cmd/api`, `cmd/worker`, `internal/httpapi`, `internal/auth`, `internal/store`, `internal/application`, `internal/platform`, `internal/tasks`).
- Shared global ATS discovery (`internal/discovery`: Greenhouse, Lever, Ashby, generic JSON-LD/HTML, deduplication, Asynq scheduling).
- Deterministic 11-filter eligibility + LLM extraction + 100-point scoring (`internal/evaluation`).
- Application preparation + versioned prompts (`internal/preparation`, `prompts/`).
- Isolated Playwright `browser-worker/` with anti-SSRF and zero-bypass stops.
- React + TypeScript + Vite + Tailwind CSS dashboard (`web/`) and Docker/Compose/CI/Monitoring (`deploy/`, `monitoring/`, `scripts/`).

## Milestone 1 — Multi-User Foundation (Current Priority)
- Multi-user registration, login, email verification, password reset, account settings, data export, and account deletion.
- `tenants` + `tenant_memberships` + `tenant_id` scoping across all tenant-owned tables and repositories + PostgreSQL RLS.
- Private object storage abstraction (`ObjectStorage`: local filesystem + MinIO/S3) with PDF & DOCX upload support (`resume_documents`).
- AI resume extraction engine (`resume_extractions`, `candidate_skills`, `candidate_projects`, `candidate_education`, `candidate_experience`) with `PENDING_CONFIRMATION` gating.
- Frontend onboarding flow: Landing -> Register -> Upload Resume -> Extraction Status -> Profile Confirmation -> Preference Setup.

## Milestone 2 — Personalized Discovery
- Global shared `companies`, `job_sources`, `jobs` evaluated independently per tenant/user (`job_assessments`).
- Reassessment triggers when a user confirms/updates their profile or preferences.
- Personalized dashboard and opportunity explorer.

## Milestone 3 — Application Intelligence
- Per-user resume version selection, answer bank, cover letter generation, and review queue.
- Strict tenant isolation on all generated materials.

## Milestone 4 — Application Execution
- Per-user isolated Playwright `BrowserContext` execution, private resume download/transfer, submission authorization, and tracking.

## Milestone 5 — SaaS Readiness
- Comprehensive multi-tenant IDOR & isolation tests (`tests/`), rate limiting, backup/recovery drills, monitoring, and privacy documentation.
