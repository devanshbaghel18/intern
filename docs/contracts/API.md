# InternPilot — REST API Contract (`/api/v1`)

## 1. Conventions
- Base URL: `/api/v1`
- Content-Type: `application/json` (except `multipart/form-data` for resume upload and `application/pdf` for download)
- Authentication: `Authorization: Bearer <token>` or `internpilot_session` HttpOnly cookie.
- Request ID: Every response includes `X-Request-ID`.
- Error envelope:
```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "human readable error message",
    "details": {},
    "request_id": "req-123"
  }
}
```
- Pagination envelope:
```json
{
  "items": [],
  "total": 42,
  "limit": 20,
  "offset": 0
}
```

## 2. Health & Auth Endpoints
- `GET /healthz` (public) -> `{"status":"ok"}`
- `GET /readyz` (public) -> checks PostgreSQL + Redis -> `200` or `503`
- `POST /api/v1/auth/login` (public, rate-limited) -> `{"email","password"}` -> `{"token","expires_at","user"}`
- `POST /api/v1/auth/logout` (auth)
- `GET /api/v1/auth/me` (auth) -> current user

## 3. Candidate Profile, Preferences & Facts
- `GET /api/v1/profile`
- `PUT /api/v1/profile`
- `POST /api/v1/profile/seed-default` — optional explicit initialization with the second-year CSE starter profile (leaving `min_stipend_monthly` unset/null)
- `GET /api/v1/preferences`
- `PUT /api/v1/preferences`
- `POST /api/v1/profile/facts`
- `GET /api/v1/profile/facts` (supports `?category=&verification_status=`)
- `PUT /api/v1/profile/facts/{id}`
- `DELETE /api/v1/profile/facts/{id}`

## 4. Resumes
- `GET /api/v1/resumes`
- `POST /api/v1/resumes` (`multipart/form-data`: `file` PDF, `name`, `specialization`, `is_default`)
- `GET /api/v1/resumes/{id}`
- `PUT /api/v1/resumes/{id}` (update metadata or set default)
- `DELETE /api/v1/resumes/{id}` (archives resume)
- `GET /api/v1/resumes/{id}/download` (authenticated attachment download)

## 5. Companies
- `GET /api/v1/companies`
- `POST /api/v1/companies`
- `GET /api/v1/companies/{id}`
- `PUT /api/v1/companies/{id}`
- `DELETE /api/v1/companies/{id}`
- `POST /api/v1/companies/{id}/scan` (trigger immediate scan via Asynq)

## 6. Jobs & Assessments
- `GET /api/v1/jobs`
  Filters: `location`, `company_id`, `role`, `min_stipend`, `work_mode`, `min_score`, `eligibility` (`PASS|FAIL|UNKNOWN|NEEDS_REVIEW`), `publication_status`, `q` (search), `sort` (`match_score|posting_date|stipend`), `order` (`asc|desc`), `limit`, `offset`.
- `GET /api/v1/jobs/stats` -> counts: `total`, `new_24h`, `eligible`, `high_priority`, `needs_review`, `rejected`.
- `GET /api/v1/jobs/{id}` -> job + latest assessment summary
- `GET /api/v1/jobs/{id}/assessment` -> full `JobAssessment`
- `POST /api/v1/jobs/{id}/reassess` -> enqueue reassessment
- `POST /api/v1/jobs/{id}/prepare` -> enqueue or run application preparation

## 7. Applications & Review Queue
- `GET /api/v1/applications` (filters: `status`, `company_id`, `limit`, `offset`)
- `GET /api/v1/applications/stats` -> counts by status (`prepared`, `awaiting_approval`, `submitted`, `needs_human_intervention`, `interview`, `offer`, `rejected`, `submission_failed`)
- `GET /api/v1/applications/{id}` -> application + job + resume + answers + latest browser task
- `PUT /api/v1/applications/{id}/draft` -> edit cover letter and answers before approval
- `POST /api/v1/applications/{id}/approve` -> transitions to `APPROVED` (and queues browser task if policy/mode allows, issuing `submission_authorization` when `AUTO` or approved submit)
- `POST /api/v1/applications/{id}/reject` -> transitions to `REJECTED` (with `reason`)
- `POST /api/v1/applications/{id}/regenerate` -> triggers `preparation` regeneration for cover letter / draft answers
- `POST /api/v1/applications/{id}/status` -> manual outcome tracking (`INTERVIEW`, `OFFER`, `OUTCOME_REJECTED`, `WITHDRAWN`, or confirming manual submission from `NEEDS_HUMAN_INTERVENTION`)
- `GET /api/v1/applications/{id}/events` -> timeline events

## 8. Control Plane & Activity
- `POST /api/v1/control/discovery/scan` -> enqueue discovery scan for all enabled companies
- `POST /api/v1/control/discovery/pause` -> `{"paused": true|false}`
- `POST /api/v1/control/applications/pause` -> `{"paused": true|false}`
- `GET /api/v1/control/status` -> worker health, DB/Redis status, discovery/application pause flags, mode, daily count/limit, last scan timestamp, alerts
- `GET /api/v1/activity` -> recent `application_events` and `audit_logs`
