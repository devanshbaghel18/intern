# InternPilot — Database Architecture

## 1. Engine & Conventions
- **Database**: PostgreSQL 16+ (tested on local PostgreSQL 18.6)
- **Driver**: `github.com/jackc/pgx/v5` + `pgxpool`
- **Primary Keys**: `UUID` generated via `gen_random_uuid()` (PostgreSQL built-in in PG13+, no extension required, or `pgcrypto`)
- **Timestamps**: `TIMESTAMPTZ NOT NULL DEFAULT now()` for `created_at` and `updated_at`
- **Migrations**: Versioned up/down SQL files in `db/migrations/` (`000001_init.up.sql`, `000001_init.down.sql`, etc.) with a `schema_migrations` tracking table.

## 2. Schema Entities

### 2.1 `users` & `auth_sessions`
Single-user authentication store (extensible later):
- `users`: `id UUID PK`, `email TEXT UNIQUE NOT NULL`, `password_hash TEXT NOT NULL`, `role TEXT NOT NULL DEFAULT 'owner'`, `created_at`, `updated_at`.
- `auth_sessions`: `id UUID PK`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `token_hash TEXT UNIQUE NOT NULL`, `expires_at TIMESTAMPTZ NOT NULL`, `revoked_at TIMESTAMPTZ`, `user_agent TEXT`, `ip_address TEXT`, `created_at`.

### 2.2 `candidate_profiles`
- `id UUID PK`
- `user_id UUID UNIQUE REFERENCES users(id) ON DELETE CASCADE`
- `full_name TEXT NOT NULL`
- `email TEXT NOT NULL`
- `phone TEXT`
- `location TEXT NOT NULL`
- `university TEXT NOT NULL`
- `degree TEXT NOT NULL`
- `major TEXT NOT NULL`
- `current_academic_year INT NOT NULL CHECK (current_academic_year BETWEEN 1 AND 6)`
- `expected_graduation_year INT NOT NULL CHECK (expected_graduation_year BETWEEN 2020 AND 2040)`
- `graduation_date DATE`
- `linkedin_url TEXT`
- `github_url TEXT`
- `portfolio_url TEXT`
- `summary TEXT`
- `skills TEXT[] NOT NULL DEFAULT '{}'`
- `technical_interests TEXT[] NOT NULL DEFAULT '{}'`
- `default_resume_id UUID` (nullable; updated when default resume changes)
- `created_at`, `updated_at`

### 2.3 `preferences`
- `id UUID PK`
- `candidate_id UUID UNIQUE NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `min_stipend_monthly BIGINT` (NULLABLE — never hardcoded!)
- `stipend_currency TEXT NOT NULL DEFAULT 'INR'`
- `allow_undisclosed_stipend BOOLEAN NOT NULL DEFAULT false`
- `allow_unpaid BOOLEAN NOT NULL DEFAULT false`
- `currency_conversion_rates JSONB NOT NULL DEFAULT '{}'::jsonb`
- `preferred_cities TEXT[] NOT NULL DEFAULT '{}'`
- `allowed_work_modes TEXT[] NOT NULL DEFAULT '{}'`
- `preferred_roles TEXT[] NOT NULL DEFAULT '{}'`
- `preferred_company_tiers TEXT[] NOT NULL DEFAULT '{}'`
- `accepted_graduation_years INT[] NOT NULL DEFAULT '{}'`
- `current_academic_year INT NOT NULL DEFAULT 2`
- `min_relevance_score INT NOT NULL DEFAULT 60 CHECK (min_relevance_score BETWEEN 0 AND 100)`
- `max_daily_applications INT NOT NULL DEFAULT 10 CHECK (max_daily_applications >= 0)`
- `application_mode TEXT NOT NULL DEFAULT 'ASSISTED' CHECK (application_mode IN ('MONITOR','ASSISTED','AUTO'))`
- `discovery_paused BOOLEAN NOT NULL DEFAULT false`
- `applications_paused BOOLEAN NOT NULL DEFAULT false`
- `created_at`, `updated_at`

### 2.4 `candidate_facts`
Verified vs unverified repository of candidate claims:
- `id UUID PK`
- `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `category TEXT NOT NULL CHECK (category IN ('education','degree','graduation_year','skill','technical_experience','project','employment','certification','achievement','personal_info','answer_bank'))`
- `fact_key TEXT NOT NULL`
- `fact_value TEXT NOT NULL`
- `proficiency TEXT CHECK (proficiency IN ('used_in_project','familiar','currently_learning','strong_working_knowledge','professional_experience') OR proficiency IS NULL)`
- `metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `source TEXT NOT NULL`
- `verification_status TEXT NOT NULL DEFAULT 'unverified' CHECK (verification_status IN ('verified','unverified','disputed'))`
- `evidence_ref TEXT`
- `recorded_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- `created_at`, `updated_at`
- Indexes: `(candidate_id, category)`, `(candidate_id, verification_status)`.

### 2.5 `resume_versions`
- `id UUID PK`
- `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `name TEXT NOT NULL`
- `specialization TEXT NOT NULL CHECK (specialization IN ('software_engineering','backend_engineering','devops_sre_infra','general'))`
- `version_number INT NOT NULL DEFAULT 1`
- `file_name TEXT NOT NULL`
- `storage_path TEXT NOT NULL`
- `content_type TEXT NOT NULL DEFAULT 'application/pdf'`
- `file_size_bytes BIGINT NOT NULL CHECK (file_size_bytes > 0)`
- `sha256_hash TEXT NOT NULL`
- `extracted_text TEXT`
- `extracted_metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `extraction_status TEXT NOT NULL DEFAULT 'pending' CHECK (extraction_status IN ('pending','completed','partial','failed'))`
- `is_default BOOLEAN NOT NULL DEFAULT false`
- `is_archived BOOLEAN NOT NULL DEFAULT false`
- `created_at`, `updated_at`
- Partial unique index: `UNIQUE (candidate_id) WHERE is_default = true AND is_archived = false`.

### 2.6 `companies`
- `id UUID PK`
- `name TEXT NOT NULL`
- `slug TEXT UNIQUE NOT NULL`
- `website_url TEXT`
- `careers_url TEXT`
- `ats_type TEXT NOT NULL CHECK (ats_type IN ('greenhouse','lever','ashby','generic','unsupported'))`
- `board_identifier TEXT`
- `company_tier TEXT NOT NULL DEFAULT 'credible_startup' CHECK (company_tier IN ('established_tech','mid_sized','credible_startup','other'))`
- `enabled BOOLEAN NOT NULL DEFAULT true`
- `scan_interval_minutes INT NOT NULL DEFAULT 360 CHECK (scan_interval_minutes >= 5)`
- `last_scanned_at TIMESTAMPTZ`
- `next_scan_at TIMESTAMPTZ`
- `last_error TEXT`
- `consecutive_failures INT NOT NULL DEFAULT 0`
- `metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at`, `updated_at`
- Indexes: `(enabled, next_scan_at)`, `(ats_type)`.

### 2.7 `job_sources`
Raw source tracking and change detection:
- `id UUID PK`
- `company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE`
- `source_type` TEXT NOT NULL CHECK (`source_type IN ('greenhouse','lever','ashby','careers_page')`)
- `external_job_id` TEXT NOT NULL
- `source_url` TEXT NOT NULL
- `raw_payload` JSONB NOT NULL DEFAULT '{}'::jsonb
- `payload_hash` TEXT NOT NULL
- `http_etag` TEXT
- `last_seen_at` TIMESTAMPTZ NOT NULL DEFAULT now()
- `last_checked_at` TIMESTAMPTZ NOT NULL DEFAULT now()
- `source_status` TEXT NOT NULL DEFAULT 'active' CHECK (`source_status IN ('active','removed','closed','error')`)
- `created_at`, `updated_at`
- `UNIQUE (company_id, source_type, external_job_id)`

### 2.8 `jobs`
Normalized deduplicated job listings:
- `id UUID PK`
- `company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE`
- `primary_source_id UUID REFERENCES job_sources(id) ON DELETE SET NULL`
- `dedupe_key TEXT UNIQUE NOT NULL`
- `title TEXT NOT NULL`
- `normalized_role_category TEXT`
- `description TEXT NOT NULL`
- `official_job_url TEXT NOT NULL`
- `application_url TEXT NOT NULL`
- `location_raw TEXT`
- `normalized_locations TEXT[] NOT NULL DEFAULT '{}'`
- `work_mode TEXT NOT NULL DEFAULT 'unknown' CHECK (work_mode IN ('remote','onsite','hybrid','unknown'))`
- `job_type TEXT NOT NULL DEFAULT 'unknown' CHECK (job_type IN ('internship','full_time','part_time','contract','unknown'))`
- `stipend_amount BIGINT`
- `stipend_currency TEXT`
- `stipend_period TEXT CHECK (stipend_period IN ('monthly','annually','hourly','unpaid','unspecified') OR stipend_period IS NULL)`
- `eligible_academic_years INT[] NOT NULL DEFAULT '{}'`
- `eligible_graduation_years INT[] NOT NULL DEFAULT '{}'`
- `required_experience_months INT`
- `required_skills TEXT[] NOT NULL DEFAULT '{}'`
- `preferred_skills TEXT[] NOT NULL DEFAULT '{}'`
- `posting_date TIMESTAMPTZ`
- `deadline TIMESTAMPTZ`
- `publication_status TEXT NOT NULL DEFAULT 'active' CHECK (publication_status IN ('active','closed','expired','removed','unknown'))`
- `verification_status TEXT NOT NULL DEFAULT 'verified' CHECK (verification_status IN ('verified','stale','unverified','unsupported'))`
- `last_verified_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- `content_hash TEXT NOT NULL`
- `raw_metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at`, `updated_at`
- Indexes: `(company_id, publication_status)`, `(work_mode)`, `(stipend_amount)`, `(posting_date DESC)`, GIN index on `normalized_locations`, `required_skills`.

### 2.9 `job_assessments`
- `id UUID PK`
- `job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE`
- `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `assessment_version TEXT NOT NULL`
- `input_hash TEXT NOT NULL`
- `eligibility_outcome TEXT NOT NULL CHECK (eligibility_outcome IN ('PASS','FAIL','UNKNOWN','NEEDS_REVIEW'))`
- `requirement_checks JSONB NOT NULL DEFAULT '[]'::jsonb`
- `match_score INT NOT NULL DEFAULT 0 CHECK (match_score BETWEEN 0 AND 100)`
- `score_breakdown JSONB NOT NULL DEFAULT '{}'::jsonb`
- `priority TEXT NOT NULL DEFAULT 'LOW' CHECK (priority IN ('HIGH','MEDIUM','LOW','EXCLUDED'))`
- `matched_skills TEXT[] NOT NULL DEFAULT '{}'`
- `missing_skills TEXT[] NOT NULL DEFAULT '{}'`
- `candidate_strengths TEXT[] NOT NULL DEFAULT '{}'`
- `rejection_reasons TEXT[] NOT NULL DEFAULT '{}'`
- `unknown_conditions TEXT[] NOT NULL DEFAULT '{}'`
- `evidence JSONB NOT NULL DEFAULT '[]'::jsonb`
- `llm_extraction JSONB NOT NULL DEFAULT '{}'::jsonb`
- `confidence DOUBLE PRECISION NOT NULL DEFAULT 0.0`
- `model_version TEXT`
- `prompt_version TEXT`
- `is_current BOOLEAN NOT NULL DEFAULT true`
- `created_at`, `updated_at`
- `UNIQUE (job_id, candidate_id, input_hash)`
- Partial unique index: `UNIQUE (job_id, candidate_id) WHERE is_current = true`.

### 2.10 `applications`
- `id UUID PK`
- `job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE`
- `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `assessment_id UUID REFERENCES job_assessments(id) ON DELETE SET NULL`
- `resume_version_id UUID REFERENCES resume_versions(id) ON DELETE SET NULL`
- `status TEXT NOT NULL CHECK (status IN ('PREPARED','AWAITING_APPROVAL','APPROVED','REJECTED','BROWSER_QUEUED','BROWSER_RUNNING','NEEDS_HUMAN_INTERVENTION','SUBMITTED','SUBMISSION_FAILED','INTERVIEW','OFFER','OUTCOME_REJECTED','WITHDRAWN'))`
- `execution_mode TEXT NOT NULL DEFAULT 'ASSISTED' CHECK (execution_mode IN ('MONITOR','ASSISTED','AUTO'))`
- `cover_letter TEXT`
- `tailoring_notes JSONB NOT NULL DEFAULT '{}'::jsonb`
- `warnings TEXT[] NOT NULL DEFAULT '{}'`
- `unknown_fields JSONB NOT NULL DEFAULT '[]'::jsonb`
- `confirmation_ref TEXT`
- `confirmation_evidence JSONB NOT NULL DEFAULT '{}'::jsonb`
- `submitted_at TIMESTAMPTZ`
- `created_at`, `updated_at`
- `UNIQUE (job_id, candidate_id)` -- hard database guarantee against duplicate applications!

### 2.11 `application_answers`
- `id` UUID PK
- `application_id UUID REFERENCES applications(id) ON DELETE CASCADE`
- `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`
- `question_key TEXT NOT NULL`
- `question_text TEXT NOT NULL`
- `answer_text TEXT`
- `classification TEXT NOT NULL CHECK (classification IN ('KNOWN','APPROVED','DRAFT','UNKNOWN','SENSITIVE','LEGAL','MANUAL'))`
- `supporting_fact_ids UUID[] NOT NULL DEFAULT '{}'`
- `source TEXT NOT NULL`
- `model_version TEXT`
- `prompt_version TEXT`
- `confidence DOUBLE PRECISION NOT NULL DEFAULT 0.0`
- `human_approved BOOLEAN NOT NULL DEFAULT false`
- `approved_at TIMESTAMPTZ`
- `is_bank_entry BOOLEAN NOT NULL DEFAULT false`
- `created_at`, `updated_at`

### 2.12 `application_events`
Append-only timeline:
- `id UUID PK`
- `application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE`
- `event_type TEXT NOT NULL`
- `from_status TEXT`
- `to_status TEXT`
- `actor_type TEXT NOT NULL CHECK (actor_type IN ('user','system','llm','browser_worker','scheduler'))`
- `actor_id TEXT`
- `message TEXT NOT NULL`
- `metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`

### 2.13 `browser_tasks`
- `id UUID PK`
- `application_id UUID NOT NULL REFERENCES applications(id)`
- `idempotency_key TEXT UNIQUE NOT NULL`
- `execution_mode TEXT NOT NULL CHECK (execution_mode IN ('MONITOR','ASSISTED','AUTO'))`
- `target_url TEXT NOT NULL`
- `expected_domain TEXT NOT NULL`
- `status TEXT NOT NULL CHECK (status IN ('PENDING','RUNNING','PAUSED_ASSISTED','NEEDS_INTERVENTION','COMPLETED','FAILED','EXPIRED','CANCELLED'))`
- `intervention_reason TEXT`
- `payload JSONB NOT NULL`
- `result JSONB NOT NULL DEFAULT '{}'::jsonb`
- `screenshot_paths TEXT[] NOT NULL DEFAULT '{}'`
- `expires_at TIMESTAMPTZ NOT NULL`
- `started_at TIMESTAMPTZ`
- `completed_at TIMESTAMPTZ`
- `created_at`, `updated_at`

### 2.14 `submission_authorizations`
- `id UUID PK`
- `application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE`
- `browser_task_id UUID REFERENCES browser_tasks(id) ON DELETE SET NULL`
- `authorized_by TEXT NOT NULL`
- `authorization_type TEXT NOT NULL CHECK (authorization_type IN ('EXPLICIT_USER_APPROVAL','AUTO_POLICY'))`
- `token_hash TEXT UNIQUE NOT NULL`
- `expires_at TIMESTAMPTZ NOT NULL`
- `used_at TIMESTAMPTZ`
- `revoked_at TIMESTAMPTZ`
- `policy_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`

### 2.15 `audit_logs`
- `id UUID PK`
- `actor_type TEXT NOT NULL`
- `actor_id TEXT NOT NULL`
- `action TEXT NOT NULL`
- `resource_type TEXT NOT NULL`
- `resource_id TEXT`
- `request_id TEXT`
- `ip_address` TEXT
- `details JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`


---

## 3. Multi-Tenant SaaS Extension (`000002_multi_tenant_saas`)

### 3.1 New Tenancy & Auth Tables
- **`tenants`**: `id UUID PK`, `name TEXT NOT NULL`, `slug TEXT UNIQUE NOT NULL`, `plan TEXT NOT NULL DEFAULT 'personal'`, `created_at`, `updated_at`.
- **`tenant_memberships`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `role TEXT NOT NULL CHECK (role IN ('owner','member'))`, `created_at`, `UNIQUE(tenant_id, user_id)`.
- **`users` additions**: `full_name TEXT`, `email_verified_at TIMESTAMPTZ`, `deleted_at TIMESTAMPTZ`.
- **`auth_sessions` additions**: `tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE`.
- **`email_verification_tokens`**: `id UUID PK`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `token_hash TEXT UNIQUE NOT NULL`, `expires_at TIMESTAMPTZ NOT NULL`, `used_at TIMESTAMPTZ`, `created_at`.
- **`password_reset_tokens`**: `id UUID PK`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `token_hash TEXT UNIQUE NOT NULL`, `expires_at TIMESTAMPTZ NOT NULL`, `used_at TIMESTAMPTZ`, `created_at`.

### 3.2 Structured Resume & Skill Intelligence Tables
- **`resume_documents`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`, `object_key TEXT NOT NULL`, `original_filename TEXT NOT NULL`, `mime_type TEXT NOT NULL CHECK (mime_type IN ('application/pdf','application/vnd.openxmlformats-officedocument.wordprocessingml.document'))`, `file_size_bytes BIGINT NOT NULL`, `sha256_hash TEXT NOT NULL`, `parsing_status TEXT NOT NULL CHECK (parsing_status IN ('PENDING','PROCESSING','EXTRACTED','FAILED'))`, `parsing_error TEXT`, `created_at`, `updated_at`.
- **`resume_extractions`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `resume_document_id UUID NOT NULL REFERENCES resume_documents(id) ON DELETE CASCADE`, `model_version TEXT NOT NULL`, `prompt_version TEXT NOT NULL`, `raw_structured_json JSONB NOT NULL`, `uncertainties JSONB NOT NULL DEFAULT '[]'::jsonb`, `status TEXT NOT NULL CHECK (status IN ('PENDING_CONFIRMATION','CONFIRMED','SUPERSEDED'))`, `confirmed_at TIMESTAMPTZ`, `created_at`.
- **`candidate_skills`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE`, `skill_name TEXT NOT NULL`, `category TEXT NOT NULL`, `evidence TEXT`, `source_section TEXT`, `evidence_type TEXT NOT NULL CHECK (evidence_type IN ('EXPLICIT_MENTION','PROJECT_EXPERIENCE','PROFESSIONAL_EMPLOYMENT','COURSEWORK','LEARNING','INFERRED_LIMITED'))`, `proficiency TEXT NOT NULL DEFAULT 'FAMILIAR'`, `confidence NUMERIC(4,3) NOT NULL DEFAULT 0.0`, `verification_status TEXT NOT NULL CHECK (verification_status IN ('PENDING_CONFIRMATION','CONFIRMED','REJECTED'))`, `resume_document_id UUID REFERENCES resume_documents(id) ON DELETE SET NULL`, `created_at`, `updated_at`.
- **`candidate_projects`**, **`candidate_education`**, **`candidate_experience`**: tenant-scoped structured tables (`tenant_id`, `candidate_id`, `verification_status`, `resume_document_id`, `created_at`, `updated_at`) for confirmed and pending-confirmation profile items.
- **`external_account_connections`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `provider TEXT NOT NULL`, `encrypted_credentials BYTEA`, `status TEXT NOT NULL`, `created_at`, `updated_at`.

### 3.3 `tenant_id` Scoping & Row-Level Security (RLS)
- Add `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE` (backfilled for any existing single-tenant row) to:
  `candidate_profiles`, `preferences`, `candidate_facts`, `resume_versions`, `job_assessments`, `applications`, `application_answers`, `application_events`, `browser_tasks`, `submission_authorizations`, `audit_logs`.
- Global shared tables remain without `tenant_id`: `companies`, `job_sources`, `jobs`.
- Enable PostgreSQL Row-Level Security (`ALTER TABLE ... ENABLE ROW LEVEL SECURITY`) on tenant-owned tables using `current_setting('app.current_tenant_id', true)::uuid`, while also enforcing `WHERE tenant_id = $1` in every repository method.

---

## 4. Personalized Discovery & Matching Extension (`000003_personalized_discovery`)

### 4.1 Global Job Attribute Extraction Cache
- **`jobs` additions**: `description_hash TEXT`, `job_version INT NOT NULL DEFAULT 1`, `extracted_attributes JSONB NOT NULL DEFAULT '{}'::jsonb`, `attributes_extracted_at TIMESTAMPTZ`.
- LLM/rule-based attribute extraction (required skills, preferred skills, responsibilities, degree/graduation/academic-year restrictions, stipend/currency/period, work mode, location, deadline) is cached against `(id, description_hash)` globally so unchanged descriptions never re-trigger LLM extraction.

### 4.2 Tenant-Scoped `job_assessments` Enhancements
- Reuse the existing `job_assessments` table (already carrying `tenant_id` + RLS from `000002_multi_tenant_saas`) rather than creating a duplicate assessment table.
- **`job_assessments` additions**:
  - `candidate_profile_version INT NOT NULL DEFAULT 1`
  - `preferences_version INT NOT NULL DEFAULT 1`
  - `job_version INT NOT NULL DEFAULT 1`
  - `is_stale BOOLEAN NOT NULL DEFAULT false`
  - `partially_matched_skills TEXT[] NOT NULL DEFAULT '{}'`
  - `explanation TEXT`
- **Indexes**:
  - `CREATE UNIQUE INDEX IF NOT EXISTS idx_job_assessments_tenant_job_current ON job_assessments (tenant_id, job_id) WHERE is_current = true;`
  - `CREATE INDEX IF NOT EXISTS idx_job_assessments_tenant_score ON job_assessments (tenant_id, is_current, eligibility_outcome, match_score DESC);`
- **Input Versioning**: `candidate_profiles.profile_version` and `preferences.preferences_version` increment on confirmed profile/preference edits; older assessments cannot overwrite newer versions.

### 4.3 Tenant-Scoped Job Interactions (`user_job_interactions`)
- **`user_job_interactions`**: `id UUID PK`, `tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`, `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE`, `is_saved BOOLEAN NOT NULL DEFAULT false`, `is_dismissed BOOLEAN NOT NULL DEFAULT false`, `dismiss_reason TEXT`, `first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `saved_at TIMESTAMPTZ`, `dismissed_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `UNIQUE(tenant_id, job_id)`.
- Protected by PostgreSQL RLS on `tenant_id` and `WHERE tenant_id = $1` in all queries.
