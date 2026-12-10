# InternPilot — Implementation Roadmap

## Phase 1: Foundation, Architecture & Contracts (Complete)
- System architecture, database schema, security boundaries, and API/event/browser-task contracts in `docs/architecture/` and `docs/contracts/`.
- Shared Go domain models, enums, interfaces, and typed errors in `internal/domain/`.
- 16-table PostgreSQL schema with UUID primary keys, deduplication constraints, and advisory-locked migrations in `db/migrations/` and `internal/store/`.

## Phase 2: Core Backend, Discovery & Evaluation (Complete)
- Chi HTTP API, bcrypt + SHA-256 session auth, rate limiting, and Asynq background task orchestration (`cmd/api/`, `cmd/worker/`, `internal/httpapi/`, `internal/auth/`, `internal/tasks/`).
- ATS discovery connectors (Greenhouse, Lever, Ashby, generic JSON-LD/HTML) with normalization, deduplication, and failure-isolated scheduling (`internal/discovery/`).
- Deterministic 11-filter eligibility engine, stipend/location/academic-year parsers, untrusted-input LLM extractor, and 100-point scoring (`internal/evaluation/`).

## Phase 3: AI Preparation, Browser Automation & Dashboard (Complete)
- Verified candidate facts, PDF resume management, question classification (`KNOWN`/`APPROVED`/`DRAFT`/`UNKNOWN`/`SENSITIVE`/`LEGAL`/`MANUAL`), and versioned prompts (`internal/preparation/`, `prompts/`).
- Isolated TypeScript/Playwright `browser-worker/` with anti-SSRF `DomainValidator`, `MONITOR`/`ASSISTED`/`AUTO` policy enforcement, and zero-bypass stops for CAPTCHA/MFA/unknown fields.
- React + TypeScript + Vite + Tailwind CSS dashboard (`web/`) covering overview, opportunity explorer, job detail, profile/facts, resumes, preferences, review queue, application tracker, and control panel.

## Phase 4: Observability, Acceptance Testing & Operations (In Progress)
- `TASK-020` (`backend`): Prometheus `/metrics` endpoint and full API lifecycle integration test.
- `TASK-021` (`testing`): `ACCEPTANCE_CRITERIA.md`, `TEST_REPORT.md`, `SECURITY_FINDINGS.md`, and concurrency/idempotency tests.
- `TASK-022` (`devops`): `scripts/` operational helpers, `monitoring/` Prometheus + Grafana configs, and complete `docs/deployment/` runbooks.

## Phase 5: Production Hardening & Live Beta
- Run live PostgreSQL + Redis + Docker Compose stack smoke tests in CI/staging.
- Configure production TLS, DNS, backup/restore drills, and real LLM provider credentials.
- Monitor initial assisted-mode runs before enabling scoped `AUTO` submission policies.
