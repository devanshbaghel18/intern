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


---

## 9. Multi-Tenant Auth, Onboarding & Account APIs (Milestone 1+)
- **Tenant Isolation**: Every authenticated endpoint resolves `(user_id, tenant_id)` from the server-side session (`auth_sessions`). Client-supplied `tenant_id` values are never trusted. Cross-tenant resource access MUST return `404` or `403`.
- **Auth & Account Lifecycle**:
  - `POST /api/v1/auth/register` -> `{"email", "password", "full_name"}` -> creates `user`, personal `tenant`, `tenant_membership` (`owner`), empty `candidate_profile` + `preferences`, issues session + email verification token (`201 Created`).
  - `POST /api/v1/auth/verify-email` -> `{"token"}` -> marks `email_verified_at`.
  - `POST /api/v1/auth/forgot-password` -> `{"email"}` -> always returns `200 OK` (no email enumeration) and enqueues/issues reset token if user exists.
  - `POST /api/v1/auth/reset-password` -> `{"token", "new_password"}` -> resets password hash and revokes existing sessions.
  - `GET /api/v1/account` -> returns user account + tenant info + onboarding status (`has_resume`, `profile_confirmed`, `preferences_configured`).
  - `PUT /api/v1/account` -> update full name / password.
  - `GET /api/v1/account/export` -> returns JSON export of all tenant-owned user data (profile, skills, projects, education, experience, preferences, applications).
  - `DELETE /api/v1/account` -> deletes user, personal tenant, object-storage resume objects, and all tenant-owned records.
- **Resume Onboarding & Extraction**:
  - `POST /api/v1/resumes/upload` -> multipart PDF or DOCX (`max 10 MiB`), stores in private object storage (`ObjectStorage`), creates `resume_documents` + `resume_versions` and enqueues `resume:extract` -> `202 Accepted`.
  - `GET /api/v1/resumes/{id}/status` -> returns `parsing_status` (`PENDING`, `PROCESSING`, `EXTRACTED`, `FAILED`), `parsing_error`, and latest `resume_extraction` summary.
  - `GET /api/v1/profile/extracted` -> returns latest `resume_extraction` + pending `candidate_skills`, `candidate_projects`, `candidate_education`, `candidate_experience` (`verification_status == PENDING_CONFIRMATION`).
  - `POST /api/v1/profile/confirm` -> confirms/edits/rejects extracted skills, projects, education, experience, and marks profile confirmed.
  - `GET /api/v1/profile/skills` / `POST /api/v1/profile/skills` / `PUT /api/v1/profile/skills/{id}` / `DELETE /api/v1/profile/skills/{id}` -> manage structured `CandidateSkill` records with evidence & proficiency.

---

## 10. Personalized Opportunities, Interactions & Profile Completeness (Milestone 2)
- All endpoints below derive `(user_id, tenant_id)` strictly from the authenticated server-side session; client-supplied `tenant_id` is ignored/rejected.
- **Personalized Opportunities Feed**:
  - `GET /api/v1/opportunities` — tenant-scoped paginated feed joining global `jobs` with the tenant's `job_assessments` and `user_job_interactions`.
    Filters: `role`, `location`, `work_mode`, `min_stipend`, `company_id`, `min_score`, `max_score`, `eligibility` (`PASS|FAIL|UNKNOWN|NEEDS_REVIEW`), `saved` (`true|false`), `include_dismissed` (`false` default), `publication_status` (`active` default), `posted_after`, `q`, `sort` (`match_score|posting_date|stipend|deadline`), `order` (`asc|desc`), `limit`, `offset`.
  - `GET /api/v1/opportunities/stats` — tenant-scoped counts: `total_matching`, `high_priority`, `worth_considering`, `saved_count`, `recently_discovered_24h`, `newly_matching`, `rejected_count`, `needs_review_count`, `pending_assessment_count`.
  - `GET /api/v1/opportunities/{jobID}` — global job details + tenant-specific `JobAssessment` (overall score, breakdown, matched/partial/missing skills, relevant projects, compatibility checks, explanation) + interaction state (`is_saved`, `is_dismissed`, `seen`).
  - `GET /api/v1/opportunities/{jobID}/assessment` — tenant-specific `JobAssessment`.
  - `POST /api/v1/opportunities/{jobID}/reassess` — enqueues idempotent tenant-scoped reassessment (`assessment:job`).
  - `POST /api/v1/opportunities/{jobID}/save` — marks job saved for the authenticated tenant (`200 OK`).
  - `DELETE /api/v1/opportunities/{jobID}/save` — unsaves job for the authenticated tenant (`200 OK`).
  - `POST /api/v1/opportunities/{jobID}/dismiss` -> `{"reason"?: string}` — marks job dismissed/not interested for the authenticated tenant (`200 OK`).
- **Profile Matches & Completeness**:
  - `GET /api/v1/profile/matches` — top personalized matches + profile completeness checklist (`resume_confirmed`, `education_confirmed`, `skills_confirmed`, `graduation_year_confirmed`, `preferences_configured`, `work_modes_configured`, `locations_configured`, `stipend_configured`, `score_percent`).
