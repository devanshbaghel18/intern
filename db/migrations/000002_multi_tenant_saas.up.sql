-- Milestone 1: Multi-Tenant SaaS Extension
-- Adds tenants, memberships, email verification & password reset tokens,
-- structured resume documents/extractions, candidate skills/projects/education/experience,
-- external account connections, tenant_id scoping on all tenant-owned tables, and RLS policies.

-- 1. Tenants & Memberships
CREATE TABLE IF NOT EXISTS tenants (
    id         UUID PRIMARY KEY,
    name       TEXT NOT NULL,
    slug       TEXT UNIQUE NOT NULL,
    plan       TEXT NOT NULL DEFAULT 'personal',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tenant_memberships (
    id         UUID PRIMARY KEY,
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_tenant_memberships_user ON tenant_memberships(user_id);

-- 2. Users & Auth Sessions extensions
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS full_name         TEXT,
    ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS deleted_at        TIMESTAMPTZ;

ALTER TABLE auth_sessions
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_auth_sessions_tenant ON auth_sessions(tenant_id);

CREATE TABLE IF NOT EXISTS email_verification_tokens (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 3. Backfill a default tenant if legacy single-tenant rows exist
DO $$
DECLARE
    legacy_tenant_id UUID := '00000000-0000-0000-0000-000000000001';
    has_legacy BOOLEAN := false;
BEGIN
    SELECT EXISTS (SELECT 1 FROM candidate_profiles) INTO has_legacy;
    IF has_legacy THEN
        INSERT INTO tenants (id, name, slug, plan)
        VALUES (legacy_tenant_id, 'Personal Workspace', 'personal-legacy', 'personal')
        ON CONFLICT (id) DO NOTHING;

        INSERT INTO tenant_memberships (id, tenant_id, user_id, role)
        SELECT gen_random_uuid(), legacy_tenant_id, u.id, 'owner'
        FROM users u
        ON CONFLICT (tenant_id, user_id) DO NOTHING;

        UPDATE auth_sessions SET tenant_id = legacy_tenant_id WHERE tenant_id IS NULL;
    END IF;
END $$;

-- 4. Add tenant_id to all tenant-owned existing tables
ALTER TABLE candidate_profiles
    ADD COLUMN IF NOT EXISTS tenant_id    UUID REFERENCES tenants(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS confirmed_at TIMESTAMPTZ;
UPDATE candidate_profiles SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE candidate_profiles ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_candidate_profiles_tenant ON candidate_profiles(tenant_id);

ALTER TABLE preferences
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE preferences p SET tenant_id = cp.tenant_id FROM candidate_profiles cp WHERE p.candidate_id = cp.id AND p.tenant_id IS NULL;
UPDATE preferences SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE preferences ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_preferences_tenant ON preferences(tenant_id);

ALTER TABLE candidate_facts
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE candidate_facts cf SET tenant_id = cp.tenant_id FROM candidate_profiles cp WHERE cf.candidate_id = cp.id AND cf.tenant_id IS NULL;
UPDATE candidate_facts SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE candidate_facts ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_candidate_facts_tenant ON candidate_facts(tenant_id);

ALTER TABLE resume_versions
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE resume_versions rv SET tenant_id = cp.tenant_id FROM candidate_profiles cp WHERE rv.candidate_id = cp.id AND rv.tenant_id IS NULL;
UPDATE resume_versions SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE resume_versions ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_resume_versions_tenant ON resume_versions(tenant_id);

ALTER TABLE job_assessments
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE job_assessments ja SET tenant_id = cp.tenant_id FROM candidate_profiles cp WHERE ja.candidate_id = cp.id AND ja.tenant_id IS NULL;
UPDATE job_assessments SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE job_assessments ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_job_assessments_tenant ON job_assessments(tenant_id);

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE applications a SET tenant_id = cp.tenant_id FROM candidate_profiles cp WHERE a.candidate_id = cp.id AND a.tenant_id IS NULL;
UPDATE applications SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE applications ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_applications_tenant ON applications(tenant_id);

ALTER TABLE application_answers
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE application_answers aa SET tenant_id = a.tenant_id FROM applications a WHERE aa.application_id = a.id AND aa.tenant_id IS NULL;
UPDATE application_answers SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE application_answers ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_application_answers_tenant ON application_answers(tenant_id);

ALTER TABLE application_events
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE application_events ae SET tenant_id = a.tenant_id FROM applications a WHERE ae.application_id = a.id AND ae.tenant_id IS NULL;
UPDATE application_events SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE application_events ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_application_events_tenant ON application_events(tenant_id);

ALTER TABLE browser_tasks
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE browser_tasks bt SET tenant_id = a.tenant_id FROM applications a WHERE bt.application_id = a.id AND bt.tenant_id IS NULL;
UPDATE browser_tasks SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE browser_tasks ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_browser_tasks_tenant ON browser_tasks(tenant_id);

ALTER TABLE submission_authorizations
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE submission_authorizations sa SET tenant_id = a.tenant_id FROM applications a WHERE sa.application_id = a.id AND sa.tenant_id IS NULL;
UPDATE submission_authorizations SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE submission_authorizations ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_submission_authorizations_tenant ON submission_authorizations(tenant_id);

ALTER TABLE audit_logs
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE;
UPDATE audit_logs SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
ALTER TABLE audit_logs ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_audit_logs_tenant ON audit_logs(tenant_id);

-- 5. Structured Resume & Skill Intelligence Tables
CREATE TABLE IF NOT EXISTS resume_documents (
    id                UUID PRIMARY KEY,
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    candidate_id      UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    object_key        TEXT NOT NULL,
    original_filename TEXT NOT NULL,
    mime_type         TEXT NOT NULL CHECK (mime_type IN ('application/pdf', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document')),
    file_size_bytes   BIGINT NOT NULL,
    sha256_hash       TEXT NOT NULL,
    parsing_status    TEXT NOT NULL CHECK (parsing_status IN ('PENDING', 'PROCESSING', 'EXTRACTED', 'FAILED')),
    parsing_error     TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_resume_documents_tenant ON resume_documents(tenant_id, candidate_id);

CREATE TABLE IF NOT EXISTS resume_extractions (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    resume_document_id  UUID NOT NULL REFERENCES resume_documents(id) ON DELETE CASCADE,
    model_version       TEXT NOT NULL,
    prompt_version      TEXT NOT NULL,
    raw_structured_json JSONB NOT NULL,
    uncertainties       JSONB NOT NULL DEFAULT '[]'::jsonb,
    status              TEXT NOT NULL CHECK (status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'SUPERSEDED')),
    confirmed_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_resume_extractions_doc ON resume_extractions(tenant_id, resume_document_id);

CREATE TABLE IF NOT EXISTS candidate_skills (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    candidate_id        UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    skill_name          TEXT NOT NULL,
    category            TEXT NOT NULL,
    evidence            TEXT,
    source_section      TEXT,
    evidence_type       TEXT NOT NULL CHECK (evidence_type IN ('EXPLICIT_MENTION', 'PROJECT_EXPERIENCE', 'PROFESSIONAL_EMPLOYMENT', 'COURSEWORK', 'LEARNING', 'INFERRED_LIMITED')),
    proficiency         TEXT NOT NULL DEFAULT 'FAMILIAR',
    confidence          NUMERIC(4,3) NOT NULL DEFAULT 0.0,
    verification_status TEXT NOT NULL CHECK (verification_status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'REJECTED')),
    resume_document_id  UUID REFERENCES resume_documents(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_candidate_skills_tenant ON candidate_skills(tenant_id, candidate_id);

CREATE TABLE IF NOT EXISTS candidate_projects (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    candidate_id        UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    description         TEXT,
    tech_stack          JSONB NOT NULL DEFAULT '[]'::jsonb,
    url                 TEXT,
    verification_status TEXT NOT NULL CHECK (verification_status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'REJECTED')),
    resume_document_id  UUID REFERENCES resume_documents(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_candidate_projects_tenant ON candidate_projects(tenant_id, candidate_id);

CREATE TABLE IF NOT EXISTS candidate_education (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    candidate_id        UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    institution         TEXT NOT NULL,
    degree              TEXT NOT NULL,
    field_of_study      TEXT,
    start_year          INT,
    end_year            INT,
    gpa                 TEXT,
    verification_status TEXT NOT NULL CHECK (verification_status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'REJECTED')),
    resume_document_id  UUID REFERENCES resume_documents(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_candidate_education_tenant ON candidate_education(tenant_id, candidate_id);

CREATE TABLE IF NOT EXISTS candidate_experience (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    candidate_id        UUID NOT NULL REFERENCES candidate_profiles(id) ON DELETE CASCADE,
    company             TEXT NOT NULL,
    role                TEXT NOT NULL,
    start_date          TEXT,
    end_date            TEXT,
    highlights          JSONB NOT NULL DEFAULT '[]'::jsonb,
    verification_status TEXT NOT NULL CHECK (verification_status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'REJECTED')),
    resume_document_id  UUID REFERENCES resume_documents(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_candidate_experience_tenant ON candidate_experience(tenant_id, candidate_id);

CREATE TABLE IF NOT EXISTS external_account_connections (
    id                    UUID PRIMARY KEY,
    tenant_id             UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id               UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider              TEXT NOT NULL,
    encrypted_credentials BYTEA,
    status                TEXT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_external_account_connections_tenant ON external_account_connections(tenant_id, user_id);

-- 6. Row-Level Security (RLS) on all tenant-owned tables
DO $$
DECLARE
    tbl TEXT;
    tenant_tables TEXT[] := ARRAY[
        'candidate_profiles',
        'preferences',
        'candidate_facts',
        'resume_versions',
        'job_assessments',
        'applications',
        'application_answers',
        'application_events',
        'browser_tasks',
        'submission_authorizations',
        'audit_logs',
        'resume_documents',
        'resume_extractions',
        'candidate_skills',
        'candidate_projects',
        'candidate_education',
        'candidate_experience',
        'external_account_connections'
    ];
BEGIN
    FOREACH tbl IN ARRAY tenant_tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_policy ON %I', tbl);
        EXECUTE format(
            'CREATE POLICY tenant_isolation_policy ON %I USING (tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid)',
            tbl
        );
    END LOOP;
END $$;
