# InternPilot — Canonical Domain Models & State Machines

All Go packages MUST import `internal/domain` (`github.com/devansh/internpilot/internal/domain`) rather than redefining these types.

## 1. Enumerations

### `ATSType`
`greenhouse` | `lever` | `ashby` | `generic` | `unsupported`

### `CompanyTier`
`established_tech` | `mid_sized` | `credible_startup` | `other`

### `WorkMode`
`remote` | `onsite` | `hybrid` | `unknown`

### `JobType`
`internship` | `full_time` | `part_time` | `contract` | `unknown`

### `StipendPeriod`
`monthly` | `annually` | `hourly` | `unpaid` | `unspecified`

### `PublicationStatus`
`active` | `closed` | `expired` | `removed` | `unknown`

### `VerificationStatus`
`verified` | `stale` | `unverified` | `unsupported`

### `EligibilityOutcome`
`PASS` | `FAIL` | `UNKNOWN` | `NEEDS_REVIEW`

### `Priority`
`HIGH` | `MEDIUM` | `LOW` | `EXCLUDED`

### `ExecutionMode`
`MONITOR` | `ASSISTED` | `AUTO`

### `FactVerificationStatus`
`verified` | `unverified` | `disputed`

### `SkillProficiency`
`used_in_project` | `familiar` | `currently_learning` | `strong_working_knowledge` | `professional_experience`

### `QuestionClassification`
`KNOWN` | `APPROVED` | `DRAFT` | `UNKNOWN` | `SENSITIVE` | `LEGAL` | `MANUAL`
- Only `KNOWN` and `APPROVED` may proceed automatically under `AUTO` mode.
- `DRAFT` requires review before submission.
- `UNKNOWN`, `SENSITIVE`, `LEGAL`, `MANUAL` always require human intervention.

### `ApplicationStatus` (State Machine)
Valid states:
- `PREPARED`
- `AWAITING_APPROVAL`
- `APPROVED`
- `REJECTED`
- `BROWSER_QUEUED`
- `BROWSER_RUNNING`
- `NEEDS_HUMAN_INTERVENTION`
- `SUBMITTED`
- `SUBMISSION_FAILED`
- `INTERVIEW`
- `OFFER`
- `OUTCOME_REJECTED`
- `WITHDRAWN`

#### Allowed State Transitions
- `PREPARED` -> `AWAITING_APPROVAL`, `APPROVED`, `REJECTED`, `WITHDRAWN`
- `AWAITING_APPROVAL` -> `APPROVED`, `REJECTED`, `PREPARED`, `WITHDRAWN`
- `APPROVED` -> `BROWSER_QUEUED`, `NEEDS_HUMAN_INTERVENTION`, `REJECTED`, `WITHDRAWN`
- `BROWSER_QUEUED` -> `BROWSER_RUNNING`, `NEEDS_HUMAN_INTERVENTION`, `SUBMISSION_FAILED`, `WITHDRAWN`
- `BROWSER_RUNNING` -> `SUBMITTED`, `SUBMISSION_FAILED`, `NEEDS_HUMAN_INTERVENTION`, `AWAITING_APPROVAL` (paused in ASSISTED mode!)
- `NEEDS_HUMAN_INTERVENTION` -> `AWAITING_APPROVAL`, `APPROVED`, `SUBMITTED` (manual user confirmation), `SUBMISSION_FAILED`, `WITHDRAWN`
- `SUBMISSION_FAILED` -> `AWAITING_APPROVAL`, `APPROVED`, `WITHDRAWN`
- `SUBMITTED` -> `INTERVIEW`, `OFFER`, `OUTCOME_REJECTED`, `WITHDRAWN`
- `INTERVIEW` -> `OFFER`, `OUTCOME_REJECTED`, `WITHDRAWN`
- Terminal states: `REJECTED`, `OFFER`, `OUTCOME_REJECTED`, `WITHDRAWN`

Arbitrary state transitions MUST return `domain.ErrInvalidStateTransition`.

## 2. Match Scoring Breakdown (Total = 100)
- `technical_skills`: 0–30
- `responsibility`: 0–25
- `education_experience`: 0–20
- `preferred_role`: 0–15
- `company_preference`: 0–10

Hard eligibility failure (`eligibility_outcome == FAIL`) MUST keep `priority == EXCLUDED` regardless of `match_score`.


---

## 3. Multi-Tenant & Skill Intelligence Models (Milestone 1+)
- `Tenant`: `id`, `name`, `slug`, `plan` (`personal`), `created_at`, `updated_at`
- `TenantMembership`: `id`, `tenant_id`, `user_id`, `role` (`owner` | `member`), `created_at`
- `ResumeDocument`: `id`, `tenant_id`, `candidate_id`, `object_key`, `original_filename`, `mime_type` (`application/pdf` | `application/vnd.openxmlformats-officedocument.wordprocessingml.document`), `file_size_bytes`, `sha256_hash`, `parsing_status` (`PENDING` | `PROCESSING` | `EXTRACTED` | `FAILED`), `parsing_error`
- `SkillEvidenceType`: `EXPLICIT_MENTION` | `PROJECT_EXPERIENCE` | `PROFESSIONAL_EMPLOYMENT` | `COURSEWORK` | `LEARNING` | `INFERRED_LIMITED`
- `SkillVerificationStatus`: `PENDING_CONFIRMATION` | `CONFIRMED` | `REJECTED`
- `CandidateSkill`: `id`, `tenant_id`, `candidate_id`, `skill_name`, `category`, `evidence`, `source_section`, `evidence_type`, `proficiency`, `confidence` (0..1), `verification_status`, `resume_document_id`
- `CandidateProject`, `CandidateEducation`, `CandidateExperience`: tenant-scoped structured records with `verification_status` (`PENDING_CONFIRMATION` | `CONFIRMED` | `REJECTED`) and `resume_document_id`.
- `ObjectStorage` interface: `PutObject`, `GetObject`, `DeleteObject`, `SignedURL` (short-lived, private).

---

## 4. Personalized Discovery & Matching Models (Milestone 2)
- `JobAttributeExtraction`: `required_skills`, `preferred_skills`, `responsibilities`, `mandatory_qualifications`, `academic_year_restrictions`, `graduation_year_restrictions`, `degree_requirements`, `work_experience`, `stipend`, `currency`, `payment_period`, `work_mode`, `location_restrictions`, `application_deadline`, `description_hash`.
- `UserJobInteraction`: `id`, `tenant_id`, `user_id`, `job_id`, `is_saved`, `is_dismissed`, `dismiss_reason`, `first_seen_at`, `saved_at`, `dismissed_at`.
- `JobAssessment` (Milestone 2 extensions): `tenant_id`, `candidate_profile_version`, `preferences_version`, `job_version`, `is_stale`, `partially_matched_skills`, `explanation`.
- `ProfileCompleteness`: `resume_confirmed`, `education_confirmed`, `skills_confirmed`, `graduation_year_confirmed`, `preferences_configured`, `work_modes_configured`, `locations_configured`, `stipend_configured`, `score_percent`.
