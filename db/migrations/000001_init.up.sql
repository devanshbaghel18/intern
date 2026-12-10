-- 000001_init.up.sql
-- Initial InternPilot PostgreSQL schema (16 tables).

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'owner',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    user_agent TEXT,
    ip_address TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_id ON auth_sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires_at ON auth_sessions (expires_at);

CREATE TABLE IF NOT EXISTS candidate_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    full_name TEXT NOT NULL,
    email TEXT NOT NULL,
    phone TEXT,
    location TEXT NOT NULL,
    university TEXT NOT NULL,
    degree TEXT NOT NULL,
    major TEXT NOT NULL,
    current_academic_year INT NOT NULL CHECK (current_academic_year BETWEEN 1 AND 6),
    expected_graduation_year INT NOT NULL CHECK (expected_graduation_year BETWEEN 2020 AND 2040),
    graduation_date DATE,
    linkedin_url TEXT,
    github_url TEXT,
    portfolio_url TEXT,
    summary TEXT,
    skills TEXT[] NOT NULL DEFAULT '{}',
    technical_interests TEXT[] NOT NULL DEFAULT '{}',
    default_resume_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID UNIQUE NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    min_stipend_monthly BIGINT CHECK (min_stipend_monthly IS NULL OR min_stipend_monthly >= 0),
    stipend_currency TEXT NOT NULL DEFAULT 'INR',
    allow_undisclosed_stipend BOOLEAN NOT NULL DEFAULT false,
    allow_unpaid BOOLEAN NOT NULL DEFAULT false,
    currency_conversion_rates JSONB NOT NULL DEFAULT '{}'::jsonb,
    preferred_cities TEXT[] NOT NULL DEFAULT '{}',
    allowed_work_modes TEXT[] NOT NULL DEFAULT '{}',
    preferred_roles TEXT[] NOT NULL DEFAULT '{}',
    preferred_company_tiers TEXT[] NOT NULL DEFAULT '{}',
    accepted_graduation_years INT[] NOT NULL DEFAULT '{}',
    current_academic_year INT NOT NULL DEFAULT 2 CHECK (current_academic_year BETWEEN 1 AND 6),
    min_relevance_score INT NOT NULL DEFAULT 60 CHECK (min_relevance_score BETWEEN 0 AND 100),
    max_daily_applications INT NOT NULL DEFAULT 10 CHECK (max_daily_applications >= 0),
    application_mode TEXT NOT NULL DEFAULT 'ASSISTED' CHECK (application_mode IN ('MONITOR', 'ASSISTED', 'AUTO')),
    discovery_paused BOOLEAN NOT NULL DEFAULT false,
    applications_paused BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS candidate_facts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN (
        'education',
        'degree',
        'graduation_year',
        'skill',
        'technical_experience',
        'project',
        'employment',
        'certification',
        'achievement',
        'personal_info',
        'answer_bank'
    )),
    fact_key TEXT NOT NULL,
    fact_value TEXT NOT NULL,
    proficiency TEXT CHECK (proficiency IS NULL OR proficiency IN (
        'used_in_project',
        'familiar',
        'currently_learning',
        'strong_working_knowledge',
        'professional_experience'
    )),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    source TEXT NOT NULL,
    verification_status TEXT NOT NULL DEFAULT 'unverified' CHECK (verification_status IN ('verified', 'unverified', 'disputed')),
    evidence_ref TEXT,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_candidate_facts_candidate_category ON candidate_facts (candidate_id, category);
CREATE INDEX IF NOT EXISTS idx_candidate_facts_candidate_verification ON candidate_facts (candidate_id, verification_status);

CREATE TABLE IF NOT EXISTS resume_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    specialization TEXT NOT NULL CHECK (specialization IN (
        'software_engineering',
        'backend_engineering',
        'devops_sre_infra',
        'general'
    )),
    version_number INT NOT NULL DEFAULT 1 CHECK (version_number >= 1),
    file_name TEXT NOT NULL,
    storage_path TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'application/pdf',
    file_size_bytes BIGINT NOT NULL CHECK (file_size_bytes > 0),
    sha256_hash TEXT NOT NULL,
    extracted_text TEXT,
    extracted_metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    extraction_status TEXT NOT NULL DEFAULT 'pending' CHECK (extraction_status IN ('pending', 'completed', 'partial', 'failed')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    is_archived BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_resume_versions_default_unique
    ON resume_versions (candidate_id)
    WHERE is_default = true AND is_archived = false;
CREATE INDEX IF NOT EXISTS idx_resume_versions_candidate_archived
    ON resume_versions (candidate_id, is_archived);

CREATE TABLE IF NOT EXISTS companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT UNIQUE NOT NULL,
    website_url TEXT,
    careers_url TEXT,
    ats_type TEXT NOT NULL CHECK (ats_type IN ('greenhouse', 'lever', 'ashby', 'generic', 'unsupported')),
    board_identifier TEXT,
    company_tier TEXT NOT NULL DEFAULT 'credible_startup' CHECK (company_tier IN ('established_tech', 'mid_sized', 'credible_startup', 'other')),
    enabled BOOLEAN NOT NULL DEFAULT true,
    scan_interval_minutes INT NOT NULL DEFAULT 360 CHECK (scan_interval_minutes >= 5),
    last_scanned_at TIMESTAMPTZ,
    next_scan_at TIMESTAMPTZ,
    last_error TEXT,
    consecutive_failures INT NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_companies_enabled_next_scan ON companies (enabled, next_scan_at);
CREATE INDEX IF NOT EXISTS idx_companies_ats_type ON companies (ats_type);

CREATE TABLE IF NOT EXISTS job_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    source_type TEXT NOT NULL CHECK (source_type IN ('greenhouse', 'lever', 'ashby', 'careers_page')),
    external_job_id TEXT NOT NULL,
    source_url TEXT NOT NULL,
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    payload_hash TEXT NOT NULL,
    http_etag TEXT,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_checked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    source_status TEXT NOT NULL DEFAULT 'active' CHECK (source_status IN ('active', 'removed', 'closed', 'error')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (company_id, source_type, external_job_id)
);

CREATE INDEX IF NOT EXISTS idx_job_sources_company_status ON job_sources (company_id, source_status);

CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    primary_source_id UUID REFERENCES job_sources(id) ON DELETE SET NULL,
    dedupe_key TEXT UNIQUE NOT NULL,
    title TEXT NOT NULL,
    normalized_role_category TEXT,
    description TEXT NOT NULL,
    official_job_url TEXT NOT NULL,
    application_url TEXT NOT NULL,
    location_raw TEXT,
    normalized_locations TEXT[] NOT NULL DEFAULT '{}',
    work_mode TEXT NOT NULL DEFAULT 'unknown' CHECK (work_mode IN ('remote', 'onsite', 'hybrid', 'unknown')),
    job_type TEXT NOT NULL DEFAULT 'unknown' CHECK (job_type IN ('internship', 'full_time', 'part_time', 'contract', 'unknown')),
    stipend_amount BIGINT CHECK (stipend_amount IS NULL OR stipend_amount >= 0),
    stipend_currency TEXT,
    stipend_period TEXT CHECK (stipend_period IS NULL OR stipend_period IN ('monthly', 'annually', 'hourly', 'unpaid', 'unspecified')),
    eligible_academic_years INT[] NOT NULL DEFAULT '{}',
    eligible_graduation_years INT[] NOT NULL DEFAULT '{}',
    required_experience_months INT CHECK (required_experience_months IS NULL OR required_experience_months >= 0),
    required_skills TEXT[] NOT NULL DEFAULT '{}',
    preferred_skills TEXT[] NOT NULL DEFAULT '{}',
    posting_date TIMESTAMPTZ,
    deadline TIMESTAMPTZ,
    publication_status TEXT NOT NULL DEFAULT 'active' CHECK (publication_status IN ('active', 'closed', 'expired', 'removed', 'unknown')),
    verification_status TEXT NOT NULL DEFAULT 'verified' CHECK (verification_status IN ('verified', 'stale', 'unverified', 'unsupported')),
    last_verified_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    content_hash TEXT NOT NULL,
    raw_metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_jobs_company_publication ON jobs (company_id, publication_status);
CREATE INDEX IF NOT EXISTS idx_jobs_work_mode ON jobs (work_mode);
CREATE INDEX IF NOT EXISTS idx_jobs_stipend_amount ON jobs (stipend_amount);
CREATE INDEX IF NOT EXISTS idx_jobs_posting_date_desc ON jobs (posting_date DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_normalized_locations_gin ON jobs USING GIN (normalized_locations);
CREATE INDEX IF NOT EXISTS idx_jobs_required_skills_gin ON jobs USING GIN (required_skills);

CREATE TABLE IF NOT EXISTS job_assessments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    assessment_version TEXT NOT NULL,
    input_hash TEXT NOT NULL,
    eligibility_outcome TEXT NOT NULL CHECK (eligibility_outcome IN ('PASS', 'FAIL', 'UNKNOWN', 'NEEDS_REVIEW')),
    requirement_checks JSONB NOT NULL DEFAULT '[]'::jsonb,
    match_score INT NOT NULL DEFAULT 0 CHECK (match_score BETWEEN 0 AND 100),
    score_breakdown JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority TEXT NOT NULL DEFAULT 'LOW' CHECK (priority IN ('HIGH', 'MEDIUM', 'LOW', 'EXCLUDED')),
    matched_skills TEXT[] NOT NULL DEFAULT '{}',
    missing_skills TEXT[] NOT NULL DEFAULT '{}',
    candidate_strengths TEXT[] NOT NULL DEFAULT '{}',
    rejection_reasons TEXT[] NOT NULL DEFAULT '{}',
    unknown_conditions TEXT[] NOT NULL DEFAULT '{}',
    evidence JSONB NOT NULL DEFAULT '[]'::jsonb,
    llm_extraction JSONB NOT NULL DEFAULT '{}'::jsonb,
    confidence DOUBLE PRECISION NOT NULL DEFAULT 0.0 CHECK (confidence >= 0.0 AND confidence <= 1.0),
    model_version TEXT,
    prompt_version TEXT,
    is_current BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (job_id, candidate_id, input_hash)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_job_assessments_current_unique
    ON job_assessments (job_id, candidate_id)
    WHERE is_current = true;
CREATE INDEX IF NOT EXISTS idx_job_assessments_candidate_current
    ON job_assessments (candidate_id, is_current, eligibility_outcome);

CREATE TABLE IF NOT EXISTS applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    assessment_id UUID REFERENCES job_assessments(id) ON DELETE SET NULL,
    resume_version_id UUID REFERENCES resume_versions(id) ON DELETE SET NULL,
    status TEXT NOT NULL CHECK (status IN (
        'PREPARED',
        'AWAITING_APPROVAL',
        'APPROVED',
        'REJECTED',
        'BROWSER_QUEUED',
        'BROWSER_RUNNING',
        'NEEDS_HUMAN_INTERVENTION',
        'SUBMITTED',
        'SUBMISSION_FAILED',
        'INTERVIEW',
        'OFFER',
        'OUTCOME_REJECTED',
        'WITHDRAWN'
    )),
    execution_mode TEXT NOT NULL DEFAULT 'ASSISTED' CHECK (execution_mode IN ('MONITOR', 'ASSISTED', 'AUTO')),
    cover_letter TEXT,
    tailoring_notes JSONB NOT NULL DEFAULT '{}'::jsonb,
    warnings TEXT[] NOT NULL DEFAULT '{}',
    unknown_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    confirmation_ref TEXT,
    confirmation_evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (job_id, candidate_id)
);

CREATE INDEX IF NOT EXISTS idx_applications_candidate_status ON applications (candidate_id, status);
CREATE INDEX IF NOT EXISTS idx_applications_submitted_at ON applications (submitted_at);

CREATE TABLE IF NOT EXISTS application_answers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID REFERENCES applications(id) ON DELETE CASCADE,
    candidate_id UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    question_key TEXT NOT NULL,
    question_text TEXT NOT NULL,
    answer_text TEXT,
    classification TEXT NOT NULL CHECK (classification IN (
        'KNOWN',
        'APPROVED',
        'DRAFT',
        'UNKNOWN',
        'SENSITIVE',
        'LEGAL',
        'MANUAL'
    )),
    supporting_fact_ids UUID[] NOT NULL DEFAULT '{}',
    source TEXT NOT NULL,
    model_version TEXT,
    prompt_version TEXT,
    confidence DOUBLE PRECISION NOT NULL DEFAULT 0.0 CHECK (confidence >= 0.0 AND confidence <= 1.0),
    human_approved BOOLEAN NOT NULL DEFAULT false,
    approved_at TIMESTAMPTZ,
    is_bank_entry BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_application_answers_app_question_unique
    ON application_answers (application_id, question_key)
    WHERE application_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_application_answers_bank_question_unique
    ON application_answers (candidate_id, question_key)
    WHERE application_id IS NULL AND is_bank_entry = true;
CREATE INDEX IF NOT EXISTS idx_application_answers_candidate_bank
    ON application_answers (candidate_id, is_bank_entry);

CREATE TABLE IF NOT EXISTS application_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    from_status TEXT,
    to_status TEXT,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('user', 'system', 'llm', 'browser_worker', 'scheduler')),
    actor_id TEXT,
    message TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_application_events_app_created ON application_events (application_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_application_events_created_desc ON application_events (created_at DESC);

CREATE TABLE IF NOT EXISTS browser_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    idempotency_key TEXT UNIQUE NOT NULL,
    execution_mode TEXT NOT NULL CHECK (execution_mode IN ('MONITOR', 'ASSISTED', 'AUTO')),
    target_url TEXT NOT NULL,
    expected_domain TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN (
        'PENDING',
        'RUNNING',
        'PAUSED_ASSISTED',
        'NEEDS_INTERVENTION',
        'COMPLETED',
        'FAILED',
        'EXPIRED',
        'CANCELLED'
    )),
    intervention_reason TEXT,
    payload JSONB NOT NULL,
    result JSONB NOT NULL DEFAULT '{}'::jsonb,
    screenshot_paths TEXT[] NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_browser_tasks_app_created ON browser_tasks (application_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_browser_tasks_status_expires ON browser_tasks (status, expires_at);

CREATE TABLE IF NOT EXISTS submission_authorizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    browser_task_id UUID REFERENCES browser_tasks(id) ON DELETE SET NULL,
    authorized_by TEXT NOT NULL,
    authorization_type TEXT NOT NULL CHECK (authorization_type IN ('EXPLICIT_USER_APPROVAL', 'AUTO_POLICY')),
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    policy_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_submission_authorizations_app_expires
    ON submission_authorizations (application_id, expires_at);

CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_type TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT,
    request_id TEXT,
    ip_address TEXT,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_created_desc ON audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON audit_logs (resource_type, resource_id);
