# InternPilot — Browser Worker Task Protocol

Transport: Go `cmd/worker` calls `browser-worker` over HTTP `POST /v1/tasks/execute` authenticated with `X-Worker-Auth` shared secret (or HMAC-SHA256 signature `X-Worker-Signature` + timestamp).
Health endpoint: `GET /healthz`.

## 1. `BrowserTaskRequest`
```json
{
  "task_id": "uuid",
  "application_id": "uuid",
  "idempotency_key": "app-<uuid>-attempt-1",
  "expected_company": "Acme Corp",
  "position": "Backend Engineering Intern",
  "official_application_url": "https://boards.greenhouse.io/acme/jobs/12345",
  "allowed_domains": ["boards.greenhouse.io", "job-boards.greenhouse.io", "acme.com"],
  "execution_mode": "ASSISTED",
  "expires_at": "2026-12-11T02:00:00Z",
  "candidate_fields": {
    "full_name": "Candidate Name",
    "email": "candidate@example.edu",
    "phone": "+91...",
    "university": "...",
    "degree": "B.Tech CSE (AI & ML)",
    "major": "Computer Science and Engineering",
    "graduation_year": "2029",
    "linkedin_url": "...",
    "github_url": "...",
    "portfolio_url": "..."
  },
  "approved_answers": [
    {
      "question_key": "why_company",
      "question_text": "Why do you want to join?",
      "answer_text": "...",
      "classification": "APPROVED"
    }
  ],
  "resume": {
    "resume_version_id": "uuid",
    "file_name": "backend_resume.pdf",
    "file_path": "/data/resumes/...",
    "sha256_hash": "..."
  },
  "submission_authorization": {
    "authorization_id": "uuid",
    "token": "raw-one-time-token",
    "expires_at": "2026-12-11T01:45:00Z"
  }
}
```

### Strict Validation Rules
1. Reject immediately (`INVALID_TASK`) if `expires_at` is in the past, required fields are missing, or `official_application_url` fails `DomainValidator`.
2. In `MONITOR` mode: navigate, verify posting is open, capture screenshot, do NOT fill any form fields.
3. In `ASSISTED` mode: fill approved fields + upload exact resume, stop BEFORE clicking final submit, return `PAUSED_ASSISTED` with screenshot and detected unknown fields.
4. In `AUTO` mode: MUST have a valid unexpired `submission_authorization`. If missing or expired, return `AUTHORIZATION_REQUIRED` without submitting.
5. Never submit if any required field is `UNKNOWN`, `SENSITIVE`, `LEGAL`, `MANUAL`, or unmapped.

## 2. `BrowserTaskResult`
```json
{
  "task_id": "uuid",
  "application_id": "uuid",
  "status": "PAUSED_ASSISTED | COMPLETED | NEEDS_INTERVENTION | FAILED | EXPIRED",
  "intervention_reason": "CAPTCHA_DETECTED | MFA_REQUIRED | LOGIN_REQUIRED | BOT_DETECTION | UNKNOWN_REQUIRED_FIELD | LEGAL_DECLARATION | UNEXPECTED_REDIRECT | UNSUPPORTED_FORM | PAYMENT_REQUEST | null",
  "ats_detected": "greenhouse | lever | ashby | generic",
  "filled_fields": ["full_name", "email"],
  "unknown_fields": [
    {
      "field_label": "Work authorization status",
      "field_type": "select",
      "required": true
    }
  ],
  "resume_uploaded": true,
  "uploaded_filename_verified": "backend_resume.pdf",
  "submitted": false,
  "confirmation_ref": null,
  "confirmation_evidence": {
    "final_url": "...",
    "page_title": "...",
    "confirmation_text": "..."
  },
  "screenshot_paths": ["/data/screenshots/task-uuid-1.png"],
  "logs": [
    {"ts": "...", "level": "info", "step": "fill_fields", "message": "Filled 6 approved fields"}
  ],
  "error": null,
  "duration_ms": 2340
}
```


---

## Multi-Tenant Context Isolation (Milestone 4)
Every `BrowserTaskPayload` MUST include `tenant_id` and `candidate_id`.
- `browser-worker` MUST create a fresh, isolated Playwright `BrowserContext` per task execution (`tenant_id` + `task_id`) and MUST NEVER reuse cookies, storage state, or credentials across tenants.
- `resume_ref` MUST resolve strictly within the tenant's private resume storage / signed access token.
