# InternPilot — Architectural Decisions (ADR Log)

## ADR-001: Modular Monolith in Go + Separate Playwright Browser Worker
- **Decision**: Keep API, discovery, evaluation, preparation, and Asynq workers in one Go module (`github.com/devansh/internpilot`), with `cmd/api` and `cmd/worker` entrypoints, plus a separate TypeScript/Node.js `browser-worker/` service.
- **Rationale**: Simplifies transactions, shared domain types (`internal/domain`), and deployment while isolating Playwright/Chromium memory and security boundaries in Node.js.

## ADR-002: Shared Canonical Domain Package (`internal/domain`)
- **Decision**: All Go packages (`store`, `httpapi`, `discovery`, `evaluation`, `preparation`, `application`, `tasks`) import `internal/domain` for structs, enums, state machine validation, and repository/service interfaces.
- **Rationale**: Prevents incompatible parallel definitions across 7 worker agents.

## ADR-003: PostgreSQL `UNIQUE(job_id, candidate_id)` + `dedupe_key`
- **Decision**: Deduplicate discovered postings via canonical `jobs.dedupe_key` (`sha256(company_id | normalized_title | canonical_app_url)`), and enforce one application per `(job_id, candidate_id)` at the DB level.
- **Rationale**: Guarantees idempotency under concurrent scans or duplicate task deliveries.

## ADR-004: Deterministic Eligibility Before/Above LLM Scoring
- **Decision**: Hard eligibility rules (`PASS`, `FAIL`, `UNKNOWN`, `NEEDS_REVIEW`) always gate suitability. A high LLM/skill score cannot promote a `FAIL` job. Unknown stipend/eligibility never silently becomes `PASS`.
- **Rationale**: Prevents wasting applications on ineligible (e.g., 3rd-year-only or 2028-only) postings.

## ADR-005: Submission Authorization Outside LLM & Browser Worker
- **Decision**: Only the Go `application` service may issue a `submission_authorizations` token (either on explicit user `approve` or deterministic `AUTO` policy verification). Neither the LLM nor `browser-worker` can authorize submission.
- **Rationale**: Prevents prompt injection or automated browser bugs from submitting unauthorized or duplicate applications.

## ADR-006: Never Hardcode Minimum Stipend or Invent FX Rates
- **Decision**: `preferences.min_stipend_monthly` is nullable and user-configured. Foreign currencies without an explicit user-configured entry in `preferences.currency_conversion_rates` are left unconverted and marked `NEEDS_REVIEW`.
- **Rationale**: Avoids hidden assumptions about candidate compensation floor or volatile exchange rates.

## ADR-007: Resume Immutability & Private Storage
- **Decision**: Original uploaded PDFs are stored on private local disk (`RESUME_STORAGE_DIR`), hashed with SHA-256, and never overwritten or exposed via unauthenticated static file routes.
- **Rationale**: Protects candidate PII and preserves provenance of uploaded files.
