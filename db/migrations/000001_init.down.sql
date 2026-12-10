-- 000001_init.down.sql
-- Rollback initial InternPilot PostgreSQL schema.

DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS submission_authorizations;
DROP TABLE IF EXISTS browser_tasks;
DROP TABLE IF EXISTS application_events;
DROP TABLE IF EXISTS application_answers;
DROP TABLE IF EXISTS applications;
DROP TABLE IF EXISTS job_assessments;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS job_sources;
DROP TABLE IF EXISTS companies;
DROP TABLE IF EXISTS resume_versions;
DROP TABLE IF EXISTS candidate_facts;
DROP TABLE IF EXISTS preferences;
DROP TABLE IF EXISTS candidate_profiles;
DROP TABLE IF EXISTS auth_sessions;
DROP TABLE IF EXISTS users;
