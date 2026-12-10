# InternPilot — Reliability & Failure Simulation Test Plan

This document defines the fault-injection and reliability verification scenarios required to ensure InternPilot fails safely, preserves data consistency, and never submits duplicate or unauthorized applications under partial outages.

---

## 1. Reliability Principles
1. **Fail Closed on Ambiguity**: Outages, timeouts, or malformed LLM responses never silently promote an application to `PASS` or `SUBMITTED`.
2. **Zero Duplicate Submissions**: Database constraints (`UNIQUE(job_id, candidate_id)`), task idempotency (`idempotency_key`), single-use `submission_authorizations`, and `asynq.MaxRetry(0)` on `AUTO` submissions guarantee at-most-once live submission.
3. **Fault Isolation**: A single company ATS failure, LLM timeout, or browser crash must not wedge unrelated scans or applications.

---

## 2. Failure Simulation Matrix

### 2.1 PostgreSQL Outage (`PG outage`)
- **Simulation**:
  1. Stop PostgreSQL or block TCP port `5432` while `cmd/api` and `cmd/worker` are running.
  2. Probe `GET /healthz` and `GET /readyz`.
  3. Trigger `GET /api/v1/jobs`, `POST /api/v1/applications/{id}/approve`, and background `job:assess`.
  4. Restore PostgreSQL and re-run requests.
- **Expected Behavior**:
  - `GET /healthz` returns `200`; `GET /readyz` returns `503` with `database_healthy: false` in `GET /api/v1/control/status`.
  - In-flight `store.WithTx` transactions roll back cleanly without leaving partial `applications` or orphaned `submission_authorizations`.
  - API returns structured `503` / `500` JSON error envelope with `X-Request-ID` (no raw SQL/DSN credentials in body or logs).
  - `pgxpool` automatically recovers connections once PostgreSQL returns; `GET /readyz` returns `200` without manual service restart.

### 2.2 Redis Outage (`Redis outage`)
- **Simulation**:
  1. Stop Redis or block TCP port `6379` while `cmd/api` and `cmd/worker` are running.
  2. Probe `GET /readyz` and `GET /api/v1/control/status`.
  3. Trigger read endpoints (`GET /api/v1/jobs`, `GET /api/v1/applications`) and enqueue endpoints (`POST /api/v1/control/discovery/scan`, `POST /api/v1/applications/{id}/approve`).
  4. Restart Redis.
- **Expected Behavior**:
  - `GET /readyz` returns `503` with `redis_healthy: false`.
  - Read endpoints backed by PostgreSQL continue serving `200` cleanly.
  - Enqueue failures fail cleanly with explicit error envelopes and do NOT mark `applications.status = BROWSER_QUEUED` or consume `submission_authorizations` if `EnqueueBrowserExecution` failed.
  - Asynq client/server reconnects automatically upon Redis recovery.

### 2.3 Browser Crash (`browser crash`)
- **Simulation**:
  1. Dispatch a `BrowserTaskRequest` to `browser-worker`, then terminate the Chromium child process (`SIGKILL`) or kill the `browser-worker` container mid-fill (`ASSISTED` or `AUTO`).
  2. Also simulate Playwright page crash (`page.close()` / OOM) during form interaction.
- **Expected Behavior**:
  - `browser-worker` cleans up any remaining context in `finally` and returns structured `FAILED` / `NEEDS_INTERVENTION` (or `cmd/worker` receives HTTP transport error).
  - `browser_tasks` transitions to `FAILED`, and `applications` transitions cleanly to `SUBMISSION_FAILED` or `NEEDS_HUMAN_INTERVENTION` (never stuck permanently in `BROWSER_RUNNING`).
  - `browser-worker` `/healthz` recovers or container supervisor restarts cleanly; subsequent tasks execute in fresh `browser.newContext()` instances.
  - Partial/crashed `AUTO` execution does NOT blindly re-submit; if submit click may have occurred, enqueue `application:verify`.

### 2.4 Duplicate Task Delivery (`duplicate task delivery`)
- **Simulation**:
  1. Enqueue `discovery:scan_company` twice in the same time bucket (`force: false`).
  2. Invoke `application:prepare` concurrently for the same `(job_id, candidate_id)` across 10 goroutines.
  3. Re-deliver an identical `application:browser_exec` payload with the same `idempotency_key` and `submission_authorization` token.
- **Expected Behavior**:
  - `discovery:scan_company` deduplicates via Asynq `TaskID("scan_company:" + company_id + ":" + time_bucket)` and `jobs.dedupe_key` (`UpsertJobFromSource` updates existing row, zero duplicates).
  - Concurrent `application:prepare` creates exactly **1** `applications` row (`UNIQUE(job_id, candidate_id)`), returning `ErrConflict` or idempotent existing record for concurrent callers.
  - Duplicate `application:browser_exec` is rejected/short-circuited by `browser_tasks.idempotency_key` uniqueness and single-use `submission_authorizations` (`used_at IS NOT NULL`).

### 2.5 LLM Failure (`LLM failure`)
- **Simulation**:
  1. Inject `domain.LLMClient` failures: context deadline exceeded (timeout), HTTP `429` / `503`, truncated/non-JSON output, JSON failing schema validation, and adversarial prompt-injection JSON (`testdata/evaluation/benchmark.json` `eval-018`..`eval-020`).
  2. Run `job:assess` and `application:prepare`.
- **Expected Behavior**:
  - Retries are strictly bounded (e.g., max 2–3 attempts with exponential backoff) and respect parent `context.Context` cancellation.
  - Invalid/malformed LLM JSON is rejected by schema validation and never persisted into `llm_extraction`.
  - If deterministic eligibility already yielded `FAIL` (e.g., 3rd-year-only or 2028-only), `eligibility_outcome` stays `FAIL` and `priority` stays `EXCLUDED` even when the LLM fails or is unavailable.
  - If LLM extraction is required and unavailable, assessment records degraded/review status (`UNKNOWN` / `NEEDS_REVIEW`) rather than `PASS`, and `preparation` never fabricates answers (`DRAFT` / `UNKNOWN` only, never `KNOWN` or `APPROVED`).
  - Cached assessments matching `(job_id, candidate_id, input_hash)` avoid redundant LLM calls.

### 2.6 Submission Timeout (`submission timeout`)
- **Simulation**:
  1. Point `browser-worker` in `AUTO` mode (with valid `submission_authorization`) at the local fixture server's `/slow-timeout?delay_ms=15000` (exceeding worker HTTP/submit timeout) or `/slow-timeout?delay_ms=2000&status=504`.
  2. Observe Asynq task retry count and post-timeout state transitions.
- **Expected Behavior**:
  - `application:browser_exec` is configured with `asynq.MaxRetry(0)` for `AUTO` mode (`docs/contracts/EVENTS.md`) — Asynq MUST NOT automatically retry the submission!
  - On timeout, `cmd/worker` enqueues `application:verify` (`critical` queue) instead of re-submitting.
  - The `submission_authorization` token is invalidated/marked used or expired so a stale retry cannot replay the submission.
  - Application transitions to `NEEDS_HUMAN_INTERVENTION` or `SUBMISSION_FAILED` (or `SUBMITTED` only if `application:verify` confirms confirmation evidence), with immutable `application_events` logging the timeout and verification step.

---

## 3. Execution Verification Commands

```bash
# Run concurrency, invariant, and fixture server timeout tests with race detector
go test -race -v ./internal/... ./tests/...

# Run browser fixture server to exercise /slow-timeout and error endpoints
go run ./testdata/browser-fixtures/cmd -addr 127.0.0.1:4100
```

Integration runs with live Docker Compose PostgreSQL + Redis fault injection (`docker compose stop postgres`, `docker compose stop redis`, `docker compose kill browser-worker`) should be executed by `testing` (T6) once `TASK-002`, `TASK-003`, `TASK-005`, and `TASK-010` are integrated into `main`.
