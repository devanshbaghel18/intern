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
