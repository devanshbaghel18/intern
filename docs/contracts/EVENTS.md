# InternPilot — Background Tasks & Events Contract (Asynq / Redis)

## 1. Queue Names
- `critical` (weight 6): `application:browser_exec`, `application:verify`
- `default` (weight 3): `job:assess`, `application:prepare`, `notification:send`
- `low` (weight 1): `discovery:scan_company`, `discovery:scan_all`, `job:verify_freshness`

## 2. Task Types & Payloads

### `discovery:scan_all`
```json
{
  "triggered_by": "scheduler|user",
  "request_id": "uuid"
}
```
Idempotency: `asynq.Unique(5 * time.Minute)`

### `discovery:scan_company`
```json
{
  "company_id": "uuid",
  "force": false,
  "request_id": "uuid"
}
```
Idempotency: `asynq.TaskID("scan_company:" + company_id + ":" + time_bucket)`
Retry: Max 3, exponential backoff, jitter. Failure of one company never fails other company scans.

### `job:verify_freshness`
```json
{
  "job_id": "uuid"
}
```

### `job:assess`
```json
{
  "job_id": "uuid",
  "candidate_id": "uuid",
  "force": false
}
```
Idempotency: checks `job_assessments` for existing `(job_id, candidate_id, input_hash)` before invoking LLM.

### `application:prepare`
```json
{
  "job_id": "uuid",
  "candidate_id": "uuid",
  "regenerate": false
}
```
Idempotency: `UNIQUE(job_id, candidate_id)` prevents duplicate application creation.

### `application:browser_exec`
```json
{
  "browser_task_id": "uuid",
  "application_id": "uuid",
  "idempotency_key": "string"
}
```
**CRITICAL RELIABILITY RULE**:
- `asynq.MaxRetry(0)` for `AUTO` submission tasks! Never blindly retry a timed-out submission.
- On timeout or crash, enqueue `application:verify` instead of re-submitting.

### `application:verify`
```json
{
  "application_id": "uuid",
  "browser_task_id": "uuid"
}
```

### `notification:send`
```json
{
  "application_id": "uuid",
  "event_type": "string",
  "message": "string"
}
```


---

## Multi-Tenant Task Payloads (Milestone 1+)
All tenant-scoped background jobs MUST include `tenant_id` and `candidate_id` (and enforce tenant isolation in the worker handler).

### `resume:extract`
```json
{
  "tenant_id": "uuid",
  "candidate_id": "uuid",
  "resume_document_id": "uuid"
}
```
Idempotency: `resume_extract:<resume_document_id>`. Extracts text from PDF/DOCX in `ObjectStorage`, runs prompt-injection-hardened structured extraction, and writes `PENDING_CONFIRMATION` records.

### `job:assess` (Updated)
```json
{
  "tenant_id": "uuid",
  "job_id": "uuid",
  "candidate_id": "uuid",
  "force": false
}
```
