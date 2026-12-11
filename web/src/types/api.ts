// Strict TypeScript contracts matching internal/domain/*.go and docs/contracts/API.md

export type ATSType = 'greenhouse' | 'lever' | 'ashby' | 'generic' | 'unsupported';

export type CompanyTier =
  | 'established_tech'
  | 'mid_sized'
  | 'credible_startup'
  | 'other';

export type WorkMode = 'remote' | 'onsite' | 'hybrid' | 'unknown';

export type JobType =
  | 'internship'
  | 'full_time'
  | 'part_time'
  | 'contract'
  | 'unknown';

export type StipendPeriod =
  | 'monthly'
  | 'annually'
  | 'hourly'
  | 'unpaid'
  | 'unspecified';

export type PublicationStatus =
  | 'active'
  | 'closed'
  | 'expired'
  | 'removed'
  | 'unknown';

export type VerificationStatus =
  | 'verified'
  | 'stale'
  | 'unverified'
  | 'unsupported';

export type EligibilityOutcome = 'PASS' | 'FAIL' | 'UNKNOWN' | 'NEEDS_REVIEW';

export type Priority = 'HIGH' | 'MEDIUM' | 'LOW' | 'EXCLUDED';

export type ExecutionMode = 'MONITOR' | 'ASSISTED' | 'AUTO';

export type FactCategory =
  | 'education'
  | 'degree'
  | 'graduation_year'
  | 'skill'
  | 'technical_experience'
  | 'project'
  | 'employment'
  | 'certification'
  | 'achievement'
  | 'personal_info'
  | 'answer_bank';

export type FactVerificationStatus = 'verified' | 'unverified' | 'disputed';

export type SkillProficiency =
  | 'used_in_project'
  | 'familiar'
  | 'currently_learning'
  | 'strong_working_knowledge'
  | 'professional_experience';

export type ResumeSpecialization =
  | 'software_engineering'
  | 'backend_engineering'
  | 'devops_sre_infra'
  | 'general';

export type QuestionClassification =
  | 'KNOWN'
  | 'APPROVED'
  | 'DRAFT'
  | 'UNKNOWN'
  | 'SENSITIVE'
  | 'LEGAL'
  | 'MANUAL';

export type ApplicationStatus =
  | 'PREPARED'
  | 'AWAITING_APPROVAL'
  | 'APPROVED'
  | 'REJECTED'
  | 'BROWSER_QUEUED'
  | 'BROWSER_RUNNING'
  | 'NEEDS_HUMAN_INTERVENTION'
  | 'SUBMITTED'
  | 'SUBMISSION_FAILED'
  | 'INTERVIEW'
  | 'OFFER'
  | 'OUTCOME_REJECTED'
  | 'WITHDRAWN';

export type BrowserTaskStatus =
  | 'PENDING'
  | 'RUNNING'
  | 'PAUSED_ASSISTED'
  | 'NEEDS_INTERVENTION'
  | 'COMPLETED'
  | 'FAILED'
  | 'EXPIRED'
  | 'CANCELLED';

export const ALLOWED_APP_TRANSITIONS: Record<
  ApplicationStatus,
  ApplicationStatus[]
> = {
  PREPARED: ['AWAITING_APPROVAL', 'APPROVED', 'REJECTED', 'WITHDRAWN'],
  AWAITING_APPROVAL: ['APPROVED', 'REJECTED', 'PREPARED', 'WITHDRAWN'],
  APPROVED: [
    'BROWSER_QUEUED',
    'NEEDS_HUMAN_INTERVENTION',
    'REJECTED',
    'WITHDRAWN',
  ],
  REJECTED: [],
  BROWSER_QUEUED: [
    'BROWSER_RUNNING',
    'NEEDS_HUMAN_INTERVENTION',
    'SUBMISSION_FAILED',
    'WITHDRAWN',
  ],
  BROWSER_RUNNING: [
    'SUBMITTED',
    'SUBMISSION_FAILED',
    'NEEDS_HUMAN_INTERVENTION',
    'AWAITING_APPROVAL',
  ],
  NEEDS_HUMAN_INTERVENTION: [
    'AWAITING_APPROVAL',
    'APPROVED',
    'SUBMITTED',
    'SUBMISSION_FAILED',
    'WITHDRAWN',
  ],
  SUBMITTED: ['INTERVIEW', 'OFFER', 'OUTCOME_REJECTED', 'WITHDRAWN'],
  SUBMISSION_FAILED: ['AWAITING_APPROVAL', 'APPROVED', 'WITHDRAWN'],
  INTERVIEW: ['OFFER', 'OUTCOME_REJECTED', 'WITHDRAWN'],
  OFFER: [],
  OUTCOME_REJECTED: [],
  WITHDRAWN: [],
};

const MANUAL_OUTCOME_STATUSES = new Set<ApplicationStatus>([
  'SUBMITTED',
  'INTERVIEW',
  'OFFER',
  'OUTCOME_REJECTED',
  'WITHDRAWN',
]);

export function getManualStatusTargets(
  current: ApplicationStatus,
): ApplicationStatus[] {
  return (ALLOWED_APP_TRANSITIONS[current] ?? []).filter((target) => {
    if (target === 'SUBMITTED') {
      return current === 'NEEDS_HUMAN_INTERVENTION';
    }
    return MANUAL_OUTCOME_STATUSES.has(target);
  });
}

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: Record<string, unknown>;
  request_id?: string;
}

export interface ApiErrorEnvelope {
  error: ApiErrorBody;
}

export interface Paginated<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}

export interface User {
  id: string;
  email: string;
  role: string;
  created_at: string;
  updated_at: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  expires_at: string;
  user: User;
}

export interface CandidateProfile {
  id: string;
  user_id: string;
  full_name: string;
  email: string;
  phone?: string | null;
  location: string;
  university: string;
  degree: string;
  major: string;
  current_academic_year: number;
  expected_graduation_year: number;
  graduation_date?: string | null;
  linkedin_url?: string | null;
  github_url?: string | null;
  portfolio_url?: string | null;
  summary?: string | null;
  skills: string[];
  technical_interests: string[];
  default_resume_id?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CandidateProfileUpdateInput {
  full_name: string;
  email: string;
  phone?: string | null;
  location: string;
  university: string;
  degree: string;
  major: string;
  current_academic_year: number;
  expected_graduation_year: number;
  graduation_date?: string | null;
  linkedin_url?: string | null;
  github_url?: string | null;
  portfolio_url?: string | null;
  summary?: string | null;
  skills: string[];
  technical_interests: string[];
  default_resume_id?: string | null;
}

export interface Preferences {
  id: string;
  candidate_id: string;
  min_stipend_monthly: number | null;
  stipend_currency: string;
  allow_undisclosed_stipend: boolean;
  allow_unpaid: boolean;
  currency_conversion_rates: Record<string, number>;
  preferred_cities: string[];
  allowed_work_modes: WorkMode[];
  preferred_roles: string[];
  preferred_company_tiers: CompanyTier[];
  accepted_graduation_years: number[];
  current_academic_year: number;
  min_relevance_score: number;
  max_daily_applications: number;
  application_mode: ExecutionMode;
  discovery_paused: boolean;
  applications_paused: boolean;
  created_at: string;
  updated_at: string;
}

export interface PreferencesUpdateInput {
  min_stipend_monthly: number | null;
  stipend_currency: string;
  allow_undisclosed_stipend: boolean;
  allow_unpaid: boolean;
  currency_conversion_rates: Record<string, number>;
  preferred_cities: string[];
  allowed_work_modes: WorkMode[];
  preferred_roles: string[];
  preferred_company_tiers: CompanyTier[];
  accepted_graduation_years: number[];
  current_academic_year: number;
  min_relevance_score: number;
  max_daily_applications: number;
  application_mode: ExecutionMode;
}

export interface CandidateFact {
  id: string;
  candidate_id: string;
  category: FactCategory;
  fact_key: string;
  fact_value: string;
  proficiency?: SkillProficiency | null;
  metadata?: Record<string, unknown>;
  source: string;
  verification_status: FactVerificationStatus;
  evidence_ref?: string | null;
  recorded_at: string;
  created_at: string;
  updated_at: string;
}

export interface CandidateFactInput {
  category: FactCategory;
  fact_key: string;
  fact_value: string;
  proficiency?: SkillProficiency | null;
  metadata?: Record<string, unknown>;
  source?: string;
  verification_status: FactVerificationStatus;
  evidence_ref?: string | null;
}

export interface ResumeVersion {
  id: string;
  candidate_id: string;
  name: string;
  specialization: ResumeSpecialization;
  version_number: number;
  file_name: string;
  content_type: string;
  file_size_bytes: number;
  sha256_hash: string;
  extracted_text?: string | null;
  extracted_metadata?: Record<string, unknown>;
  extraction_status: string;
  is_default: boolean;
  is_archived: boolean;
  created_at: string;
  updated_at: string;
}

export interface ResumeUpdateInput {
  name?: string;
  specialization?: ResumeSpecialization;
  is_default?: boolean;
}

export interface Company {
  id: string;
  name: string;
  slug: string;
  website_url?: string | null;
  careers_url?: string | null;
  ats_type: ATSType;
  board_identifier?: string | null;
  company_tier: CompanyTier;
  enabled: boolean;
  scan_interval_minutes: number;
  last_scanned_at?: string | null;
  next_scan_at?: string | null;
  last_error?: string | null;
  consecutive_failures: number;
  metadata?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface CompanyInput {
  name: string;
  slug?: string;
  website_url?: string | null;
  careers_url?: string | null;
  ats_type: ATSType;
  board_identifier?: string | null;
  company_tier: CompanyTier;
  enabled: boolean;
  scan_interval_minutes: number;
}

export interface Job {
  id: string;
  company_id: string;
  company_name?: string;
  primary_source_id?: string | null;
  dedupe_key: string;
  title: string;
  normalized_role_category?: string | null;
  description: string;
  official_job_url: string;
  application_url: string;
  location_raw?: string | null;
  normalized_locations: string[];
  work_mode: WorkMode;
  job_type: JobType;
  stipend_amount: number | null;
  stipend_currency: string | null;
  stipend_period: StipendPeriod | null;
  eligible_academic_years: number[];
  eligible_graduation_years: number[];
  required_experience_months: number | null;
  required_skills: string[];
  preferred_skills: string[];
  posting_date?: string | null;
  deadline?: string | null;
  publication_status: PublicationStatus;
  verification_status: VerificationStatus;
  last_verified_at: string;
  content_hash: string;
  raw_metadata?: unknown;
  created_at: string;
  updated_at: string;
}

export interface RequirementCheck {
  rule: string;
  outcome: EligibilityOutcome;
  reason: string;
  evidence?: string;
}

export interface ScoreBreakdown {
  technical_skills: number; // max 30
  responsibility: number; // max 25
  education_experience: number; // max 20
  preferred_role: number; // max 15
  company_preference: number; // max 10
}

export interface JobAssessment {
  id: string;
  job_id: string;
  candidate_id: string;
  assessment_version: string;
  input_hash: string;
  eligibility_outcome: EligibilityOutcome;
  requirement_checks: RequirementCheck[];
  match_score: number;
  score_breakdown: ScoreBreakdown;
  priority: Priority;
  matched_skills: string[];
  missing_skills: string[];
  candidate_strengths: string[];
  rejection_reasons: string[];
  unknown_conditions: string[];
  evidence?: unknown;
  llm_extraction?: unknown;
  confidence: number;
  model_version?: string | null;
  prompt_version?: string | null;
  is_current: boolean;
  created_at: string;
  updated_at: string;
}

export interface JobWithAssessment {
  job: Job;
  assessment?: JobAssessment | null;
  application_status?: ApplicationStatus | string | null;
}

export interface JobFilter {
  location?: string;
  company_id?: string;
  role?: string;
  min_stipend?: number;
  work_mode?: WorkMode;
  min_score?: number;
  eligibility?: EligibilityOutcome;
  publication_status?: PublicationStatus;
  q?: string;
  sort?: 'match_score' | 'posting_date' | 'stipend';
  order?: 'asc' | 'desc';
  limit?: number;
  offset?: number;
}

export interface JobStats {
  total: number;
  new_24h: number;
  eligible: number;
  high_priority: number;
  needs_review: number;
  rejected: number;
}

export interface UnknownFormField {
  field_label?: string;
  label?: string;
  field_name?: string;
  field_type?: string;
  required?: boolean;
  reason?: string;
  [key: string]: unknown;
}

export interface Application {
  id: string;
  job_id: string;
  candidate_id: string;
  assessment_id?: string | null;
  resume_version_id?: string | null;
  status: ApplicationStatus;
  execution_mode: ExecutionMode;
  cover_letter?: string | null;
  tailoring_notes?: unknown;
  warnings: string[];
  unknown_fields?: UnknownFormField[] | Record<string, unknown> | null;
  confirmation_ref?: string | null;
  confirmation_evidence?: Record<string, unknown> | null;
  submitted_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ApplicationAnswer {
  id: string;
  application_id?: string | null;
  candidate_id: string;
  question_key: string;
  question_text: string;
  answer_text?: string | null;
  classification: QuestionClassification;
  supporting_fact_ids: string[];
  source: string;
  model_version?: string | null;
  prompt_version?: string | null;
  confidence: number;
  human_approved: boolean;
  approved_at?: string | null;
  is_bank_entry: boolean;
  created_at: string;
  updated_at: string;
}

export interface ApplicationEvent {
  id: string;
  application_id: string;
  event_type: string;
  from_status?: string | null;
  to_status?: string | null;
  actor_type: string;
  actor_id?: string | null;
  message: string;
  metadata?: unknown;
  created_at: string;
}

export interface BrowserTask {
  id: string;
  application_id: string;
  idempotency_key: string;
  execution_mode: ExecutionMode;
  target_url: string;
  expected_domain: string;
  status: BrowserTaskStatus;
  intervention_reason?: string | null;
  payload?: unknown;
  result?: {
    ats_detected?: string;
    filled_fields?: string[];
    unknown_fields?: UnknownFormField[];
    resume_uploaded?: boolean;
    uploaded_filename_verified?: string;
    submitted?: boolean;
    confirmation_ref?: string | null;
    error?: string | null;
    duration_ms?: number;
    logs?: Array<{ ts?: string; level?: string; step?: string; message?: string }>;
  } | null;
  screenshot_paths: string[];
  expires_at: string;
  started_at?: string | null;
  completed_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ApplicationDetail {
  application: Application;
  job?: Job | null;
  resume?: ResumeVersion | null;
  answers: ApplicationAnswer[];
  latest_browser_task?: BrowserTask | null;
}

export interface ApplicationStats {
  total: number;
  prepared: number;
  awaiting_approval: number;
  approved: number;
  submitted: number;
  submission_failed: number;
  needs_human_intervention: number;
  interview: number;
  offer: number;
  rejected: number;
  submitted_today: number;
}

export interface ApplicationDraftUpdate {
  cover_letter?: string | null;
  resume_version_id?: string | null;
  answers?: Array<{
    id?: string;
    question_key: string;
    question_text?: string;
    answer_text: string;
    approve?: boolean;
  }>;
}

export interface ApproveApplicationResponse {
  application: Application;
  browser_task?: BrowserTask | null;
  authorization_issued: boolean;
}

export type PrepareApplicationResponse =
  | Application
  | { status: string; job_id: string; application?: Application };

export interface ControlStatus {
  database_healthy: boolean;
  redis_healthy: boolean;
  browser_worker_ready: boolean;
  discovery_paused: boolean;
  applications_paused: boolean;
  application_mode: ExecutionMode | string;
  daily_submitted: number;
  daily_limit: number;
  last_scan_at?: string | null;
  alerts: string[];
}

export interface ActivityItem {
  id: string;
  kind: 'application_event' | 'audit_log' | string;
  title: string;
  message: string;
  resource_id?: string | null;
  metadata?: unknown;
  created_at: string;
}

// Multi-Tenant Auth, Onboarding & Account Contracts (Milestone 1+)

export interface Tenant {
  id: string;
  name: string;
  slug: string;
  plan: string;
  created_at: string;
  updated_at: string;
}

export interface RegisterRequest {
  email: string;
  password: string;
  full_name: string;
}

export interface RegisterResponse {
  token: string;
  expires_at: string;
  user: User & { full_name?: string; email_verified_at?: string | null };
  tenant: Tenant;
  verification_token?: string;
}

export interface OnboardingStatus {
  has_resume: boolean;
  profile_confirmed: boolean;
  preferences_configured: boolean;
}

export interface AccountResponse {
  user: User & { full_name?: string; email_verified_at?: string | null };
  tenant: Tenant;
  onboarding: OnboardingStatus;
}

export interface AccountUpdateInput {
  full_name?: string;
  current_password?: string;
  new_password?: string;
}

export type ResumeParsingStatus =
  | 'PENDING'
  | 'PROCESSING'
  | 'EXTRACTED'
  | 'FAILED';

export interface ResumeDocument {
  id: string;
  tenant_id: string;
  candidate_id: string;
  object_key: string;
  original_filename: string;
  mime_type: string;
  file_size_bytes: number;
  sha256_hash: string;
  parsing_status: ResumeParsingStatus;
  parsing_error?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ResumeStatusResponse {
  resume_document: ResumeDocument;
  extraction?: {
    id: string;
    status: string;
    model_version?: string;
    prompt_version?: string;
    uncertainties?: string[];
    created_at: string;
  } | null;
}

export type SkillEvidenceType =
  | 'EXPLICIT_MENTION'
  | 'PROJECT_EXPERIENCE'
  | 'PROFESSIONAL_EMPLOYMENT'
  | 'COURSEWORK'
  | 'LEARNING'
  | 'INFERRED_LIMITED';

export type SkillVerificationStatus =
  | 'PENDING_CONFIRMATION'
  | 'CONFIRMED'
  | 'REJECTED';

export interface CandidateSkill {
  id: string;
  tenant_id: string;
  candidate_id: string;
  skill_name: string;
  category: string;
  evidence?: string | null;
  source_section?: string | null;
  evidence_type: SkillEvidenceType;
  proficiency: string;
  confidence: number;
  verification_status: SkillVerificationStatus;
  resume_document_id?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CandidateSkillInput {
  skill_name: string;
  category: string;
  evidence?: string;
  source_section?: string;
  evidence_type?: SkillEvidenceType;
  proficiency?: string;
  verification_status?: SkillVerificationStatus;
}

export interface CandidateProject {
  id: string;
  name: string;
  description?: string | null;
  tech_stack?: string[];
  achievements?: string[];
  verification_status: SkillVerificationStatus;
}

export interface CandidateEducation {
  id: string;
  university: string;
  degree: string;
  specialization?: string | null;
  graduation_year?: number | null;
  dates?: string | null;
  verification_status: SkillVerificationStatus;
}

export interface CandidateExperience {
  id: string;
  organization: string;
  role_title: string;
  responsibilities?: string | null;
  dates?: string | null;
  verification_status: SkillVerificationStatus;
}

export interface ExtractedProfileResponse {
  extraction_id?: string | null;
  status: string;
  profile?: Partial<CandidateProfile> | null;
  skills: CandidateSkill[];
  projects: CandidateProject[];
  education: CandidateEducation[];
  experience: CandidateExperience[];
  uncertainties: string[];
  suggested_role_categories?: string[];
}

export interface ProfileConfirmRequest {
  profile?: Partial<CandidateProfile>;
  skills?: Array<Partial<CandidateSkill> & { id?: string }>;
  projects?: Array<Partial<CandidateProject> & { id?: string }>;
  education?: Array<Partial<CandidateEducation> & { id?: string }>;
  experience?: Array<Partial<CandidateExperience> & { id?: string }>;
}
