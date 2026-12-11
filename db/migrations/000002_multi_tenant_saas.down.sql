-- Rollback Milestone 1: Multi-Tenant SaaS Extension

DO $$
DECLARE
    tbl TEXT;
    tenant_tables TEXT[] := ARRAY[
        'external_account_connections',
        'candidate_experience',
        'candidate_education',
        'candidate_projects',
        'candidate_skills',
        'resume_extractions',
        'resume_documents',
        'audit_logs',
        'submission_authorizations',
        'browser_tasks',
        'application_events',
        'application_answers',
        'applications',
        'job_assessments',
        'resume_versions',
        'candidate_facts',
        'preferences',
        'candidate_profiles'
    ];
BEGIN
    FOREACH tbl IN ARRAY tenant_tables LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_policy ON %I', tbl);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', tbl);
    END LOOP;
END $$;

DROP TABLE IF EXISTS external_account_connections;
DROP TABLE IF EXISTS candidate_experience;
DROP TABLE IF EXISTS candidate_education;
DROP TABLE IF EXISTS candidate_projects;
DROP TABLE IF EXISTS candidate_skills;
DROP TABLE IF EXISTS resume_extractions;
DROP TABLE IF EXISTS resume_documents;

ALTER TABLE audit_logs DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE submission_authorizations DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE browser_tasks DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE application_events DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE application_answers DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE applications DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE job_assessments DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE resume_versions DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE candidate_facts DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE preferences DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE candidate_profiles DROP COLUMN IF EXISTS confirmed_at, DROP COLUMN IF EXISTS tenant_id;

DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS email_verification_tokens;
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE users DROP COLUMN IF EXISTS deleted_at, DROP COLUMN IF EXISTS email_verified_at, DROP COLUMN IF EXISTS full_name;
DROP TABLE IF EXISTS tenant_memberships;
DROP TABLE IF EXISTS tenants;
