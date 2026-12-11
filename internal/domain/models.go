package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	FullName        *string    `json:"full_name,omitempty"`
	PasswordHash    string     `json:"-"`
	Role            string     `json:"role"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type AuthSession struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	TenantID  uuid.UUID  `json:"tenant_id,omitempty"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	UserAgent string     `json:"user_agent,omitempty"`
	IPAddress string     `json:"ip_address,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type Tenant struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Plan      string    `json:"plan"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TenantMembership struct {
	ID        uuid.UUID `json:"id"`
	TenantID  uuid.UUID `json:"tenant_id"`
	UserID    uuid.UUID `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type VerificationToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type CandidateProfile struct {
	ID                     uuid.UUID  `json:"id"`
	TenantID               uuid.UUID  `json:"tenant_id,omitempty"`
	UserID                 uuid.UUID  `json:"user_id"`
	FullName               string     `json:"full_name"`
	Email                  string     `json:"email"`
	Phone                  *string    `json:"phone,omitempty"`
	Location               string     `json:"location"`
	University             string     `json:"university"`
	Degree                 string     `json:"degree"`
	Major                  string     `json:"major"`
	CurrentAcademicYear    int        `json:"current_academic_year"`
	ExpectedGraduationYear int        `json:"expected_graduation_year"`
	GraduationDate         *time.Time `json:"graduation_date,omitempty"`
	LinkedInURL            *string    `json:"linkedin_url,omitempty"`
	GitHubURL              *string    `json:"github_url,omitempty"`
	PortfolioURL           *string    `json:"portfolio_url,omitempty"`
	Summary                *string    `json:"summary,omitempty"`
	Skills                 []string   `json:"skills"`
	TechnicalInterests     []string   `json:"technical_interests"`
	DefaultResumeID        *uuid.UUID `json:"default_resume_id,omitempty"`
	ConfirmedAt            *time.Time `json:"confirmed_at,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type Preferences struct {
	ID                      uuid.UUID          `json:"id"`
	TenantID                uuid.UUID          `json:"tenant_id,omitempty"`
	CandidateID             uuid.UUID          `json:"candidate_id"`
	MinStipendMonthly       *int64             `json:"min_stipend_monthly"` // Nullable; never hardcoded
	StipendCurrency         string             `json:"stipend_currency"`
	AllowUndisclosedStipend bool               `json:"allow_undisclosed_stipend"`
	AllowUnpaid             bool               `json:"allow_unpaid"`
	CurrencyConversionRates map[string]float64 `json:"currency_conversion_rates"`
	PreferredCities         []string           `json:"preferred_cities"`
	AllowedWorkModes        []WorkMode         `json:"allowed_work_modes"`
	PreferredRoles          []string           `json:"preferred_roles"`
	PreferredCompanyTiers   []CompanyTier      `json:"preferred_company_tiers"`
	AcceptedGraduationYears []int              `json:"accepted_graduation_years"`
	CurrentAcademicYear     int                `json:"current_academic_year"`
	MinRelevanceScore       int                `json:"min_relevance_score"`
	MaxDailyApplications    int                `json:"max_daily_applications"`
	ApplicationMode         ExecutionMode      `json:"application_mode"`
	DiscoveryPaused         bool               `json:"discovery_paused"`
	ApplicationsPaused      bool               `json:"applications_paused"`
	CreatedAt               time.Time          `json:"created_at"`
	UpdatedAt               time.Time          `json:"updated_at"`
}

type CandidateFact struct {
	ID                 uuid.UUID              `json:"id"`
	TenantID           uuid.UUID              `json:"tenant_id,omitempty"`
	CandidateID        uuid.UUID              `json:"candidate_id"`
	Category           FactCategory           `json:"category"`
	FactKey            string                 `json:"fact_key"`
	FactValue          string                 `json:"fact_value"`
	Proficiency        *SkillProficiency      `json:"proficiency,omitempty"`
	Metadata           json.RawMessage        `json:"metadata"`
	Source             string                 `json:"source"`
	VerificationStatus FactVerificationStatus `json:"verification_status"`
	EvidenceRef        *string                `json:"evidence_ref,omitempty"`
	RecordedAt         time.Time              `json:"recorded_at"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
}

type ResumeVersion struct {
	ID                uuid.UUID            `json:"id"`
	TenantID          uuid.UUID            `json:"tenant_id,omitempty"`
	CandidateID       uuid.UUID            `json:"candidate_id"`
	Name              string               `json:"name"`
	Specialization    ResumeSpecialization `json:"specialization"`
	VersionNumber     int                  `json:"version_number"`
	FileName          string               `json:"file_name"`
	StoragePath       string               `json:"-"` // Never expose internal file path over API
	ContentType       string               `json:"content_type"`
	FileSizeBytes     int64                `json:"file_size_bytes"`
	SHA256Hash        string               `json:"sha256_hash"`
	ExtractedText     *string              `json:"extracted_text,omitempty"`
	ExtractedMetadata json.RawMessage      `json:"extracted_metadata"`
	ExtractionStatus  string               `json:"extraction_status"`
	IsDefault         bool                 `json:"is_default"`
	IsArchived        bool                 `json:"is_archived"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}

type Company struct {
	ID                  uuid.UUID       `json:"id"`
	Name                string          `json:"name"`
	Slug                string          `json:"slug"`
	WebsiteURL          *string         `json:"website_url,omitempty"`
	CareersURL          *string         `json:"careers_url,omitempty"`
	ATSType             ATSType         `json:"ats_type"`
	BoardIdentifier     *string         `json:"board_identifier,omitempty"`
	CompanyTier         CompanyTier     `json:"company_tier"`
	Enabled             bool            `json:"enabled"`
	ScanIntervalMinutes int             `json:"scan_interval_minutes"`
	LastScannedAt       *time.Time      `json:"last_scanned_at,omitempty"`
	NextScanAt          *time.Time      `json:"next_scan_at,omitempty"`
	LastError           *string         `json:"last_error,omitempty"`
	ConsecutiveFailures int             `json:"consecutive_failures"`
	Metadata            json.RawMessage `json:"metadata"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type JobSource struct {
	ID            uuid.UUID       `json:"id"`
	CompanyID     uuid.UUID       `json:"company_id"`
	SourceType    string          `json:"source_type"`
	ExternalJobID string          `json:"external_job_id"`
	SourceURL     string          `json:"source_url"`
	RawPayload    json.RawMessage `json:"raw_payload"`
	PayloadHash   string          `json:"payload_hash"`
	HTTPEtag      *string         `json:"http_etag,omitempty"`
	LastSeenAt    time.Time       `json:"last_seen_at"`
	LastCheckedAt time.Time       `json:"last_checked_at"`
	SourceStatus  string          `json:"source_status"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type Job struct {
	ID                       uuid.UUID          `json:"id"`
	CompanyID                uuid.UUID          `json:"company_id"`
	CompanyName              string             `json:"company_name,omitempty"`
	PrimarySourceID          *uuid.UUID         `json:"primary_source_id,omitempty"`
	DedupeKey                string             `json:"dedupe_key"`
	Title                    string             `json:"title"`
	NormalizedRoleCategory   *string            `json:"normalized_role_category,omitempty"`
	Description              string             `json:"description"`
	OfficialJobURL           string             `json:"official_job_url"`
	ApplicationURL           string             `json:"application_url"`
	LocationRaw              *string            `json:"location_raw,omitempty"`
	NormalizedLocations      []string           `json:"normalized_locations"`
	WorkMode                 WorkMode           `json:"work_mode"`
	JobType                  JobType            `json:"job_type"`
	StipendAmount            *int64             `json:"stipend_amount"`
	StipendCurrency          *string            `json:"stipend_currency"`
	StipendPeriod            *StipendPeriod     `json:"stipend_period"`
	EligibleAcademicYears    []int              `json:"eligible_academic_years"`
	EligibleGraduationYears  []int              `json:"eligible_graduation_years"`
	RequiredExperienceMonths *int               `json:"required_experience_months"`
	RequiredSkills           []string           `json:"required_skills"`
	PreferredSkills          []string           `json:"preferred_skills"`
	PostingDate              *time.Time         `json:"posting_date,omitempty"`
	Deadline                 *time.Time         `json:"deadline,omitempty"`
	PublicationStatus        PublicationStatus  `json:"publication_status"`
	VerificationStatus       VerificationStatus `json:"verification_status"`
	LastVerifiedAt           time.Time          `json:"last_verified_at"`
	ContentHash              string             `json:"content_hash"`
	RawMetadata              json.RawMessage    `json:"raw_metadata"`
	CreatedAt                time.Time          `json:"created_at"`
	UpdatedAt                time.Time          `json:"updated_at"`
}

type RequirementCheck struct {
	Rule     string             `json:"rule"`
	Outcome  EligibilityOutcome `json:"outcome"`
	Reason   string             `json:"reason"`
	Evidence string             `json:"evidence,omitempty"`
}

type ScoreBreakdown struct {
	TechnicalSkills     int `json:"technical_skills"`     // max 30
	Responsibility      int `json:"responsibility"`       // max 25
	EducationExperience int `json:"education_experience"` // max 20
	PreferredRole       int `json:"preferred_role"`       // max 15
	CompanyPreference   int `json:"company_preference"`   // max 10
}

type JobAssessment struct {
	ID                 uuid.UUID          `json:"id"`
	JobID              uuid.UUID          `json:"job_id"`
	CandidateID        uuid.UUID          `json:"candidate_id"`
	AssessmentVersion  string             `json:"assessment_version"`
	InputHash          string             `json:"input_hash"`
	EligibilityOutcome EligibilityOutcome `json:"eligibility_outcome"`
	RequirementChecks  []RequirementCheck `json:"requirement_checks"`
	MatchScore         int                `json:"match_score"`
	ScoreBreakdown     ScoreBreakdown     `json:"score_breakdown"`
	Priority           Priority           `json:"priority"`
	MatchedSkills      []string           `json:"matched_skills"`
	MissingSkills      []string           `json:"missing_skills"`
	CandidateStrengths []string           `json:"candidate_strengths"`
	RejectionReasons   []string           `json:"rejection_reasons"`
	UnknownConditions  []string           `json:"unknown_conditions"`
	Evidence           json.RawMessage    `json:"evidence"`
	LLMExtraction      json.RawMessage    `json:"llm_extraction"`
	Confidence         float64            `json:"confidence"`
	ModelVersion       *string            `json:"model_version,omitempty"`
	PromptVersion      *string            `json:"prompt_version,omitempty"`
	IsCurrent          bool               `json:"is_current"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

type JobWithAssessment struct {
	Job               Job            `json:"job"`
	Assessment        *JobAssessment `json:"assessment,omitempty"`
	ApplicationStatus *string        `json:"application_status,omitempty"`
}

type Application struct {
	ID                   uuid.UUID         `json:"id"`
	JobID                uuid.UUID         `json:"job_id"`
	CandidateID          uuid.UUID         `json:"candidate_id"`
	AssessmentID         *uuid.UUID        `json:"assessment_id,omitempty"`
	ResumeVersionID      *uuid.UUID        `json:"resume_version_id,omitempty"`
	Status               ApplicationStatus `json:"status"`
	ExecutionMode        ExecutionMode     `json:"execution_mode"`
	CoverLetter          *string           `json:"cover_letter,omitempty"`
	TailoringNotes       json.RawMessage   `json:"tailoring_notes"`
	Warnings             []string          `json:"warnings"`
	UnknownFields        json.RawMessage   `json:"unknown_fields"`
	ConfirmationRef      *string           `json:"confirmation_ref,omitempty"`
	ConfirmationEvidence json.RawMessage   `json:"confirmation_evidence"`
	SubmittedAt          *time.Time        `json:"submitted_at,omitempty"`
	CreatedAt            time.Time         `json:"created_at"`
	UpdatedAt            time.Time         `json:"updated_at"`
}

type ApplicationAnswer struct {
	ID                uuid.UUID              `json:"id"`
	ApplicationID     *uuid.UUID             `json:"application_id,omitempty"`
	CandidateID       uuid.UUID              `json:"candidate_id"`
	QuestionKey       string                 `json:"question_key"`
	QuestionText      string                 `json:"question_text"`
	AnswerText        *string                `json:"answer_text,omitempty"`
	Classification    QuestionClassification `json:"classification"`
	SupportingFactIDs []uuid.UUID            `json:"supporting_fact_ids"`
	Source            string                 `json:"source"`
	ModelVersion      *string                `json:"model_version,omitempty"`
	PromptVersion     *string                `json:"prompt_version,omitempty"`
	Confidence        float64                `json:"confidence"`
	HumanApproved     bool                   `json:"human_approved"`
	ApprovedAt        *time.Time             `json:"approved_at,omitempty"`
	IsBankEntry       bool                   `json:"is_bank_entry"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type ApplicationEvent struct {
	ID            uuid.UUID       `json:"id"`
	ApplicationID uuid.UUID       `json:"application_id"`
	EventType     string          `json:"event_type"`
	FromStatus    *string         `json:"from_status,omitempty"`
	ToStatus      *string         `json:"to_status,omitempty"`
	ActorType     string          `json:"actor_type"`
	ActorID       *string         `json:"actor_id,omitempty"`
	Message       string          `json:"message"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     time.Time       `json:"created_at"`
}

type BrowserTask struct {
	ID                 uuid.UUID         `json:"id"`
	ApplicationID      uuid.UUID         `json:"application_id"`
	IdempotencyKey     string            `json:"idempotency_key"`
	ExecutionMode      ExecutionMode     `json:"execution_mode"`
	TargetURL          string            `json:"target_url"`
	ExpectedDomain     string            `json:"expected_domain"`
	Status             BrowserTaskStatus `json:"status"`
	InterventionReason *string           `json:"intervention_reason,omitempty"`
	Payload            json.RawMessage   `json:"payload"`
	Result             json.RawMessage   `json:"result"`
	ScreenshotPaths    []string          `json:"screenshot_paths"`
	ExpiresAt          time.Time         `json:"expires_at"`
	StartedAt          *time.Time        `json:"started_at,omitempty"`
	CompletedAt        *time.Time        `json:"completed_at,omitempty"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

type BrowserTaskRequest struct {
	TaskID                  uuid.UUID               `json:"task_id"`
	ApplicationID           uuid.UUID               `json:"application_id"`
	IdempotencyKey          string                  `json:"idempotency_key"`
	ExpectedCompany         string                  `json:"expected_company"`
	Position                string                  `json:"position"`
	OfficialApplicationURL  string                  `json:"official_application_url"`
	AllowedDomains          []string                `json:"allowed_domains"`
	ExecutionMode           ExecutionMode           `json:"execution_mode"`
	ExpiresAt               time.Time               `json:"expires_at"`
	CandidateFields         map[string]string       `json:"candidate_fields"`
	ApprovedAnswers         []BrowserApprovedAnswer `json:"approved_answers"`
	Resume                  BrowserResumeRef        `json:"resume"`
	SubmissionAuthorization *BrowserSubmissionAuth  `json:"submission_authorization,omitempty"`
}

type BrowserApprovedAnswer struct {
	QuestionKey    string                 `json:"question_key"`
	QuestionText   string                 `json:"question_text"`
	AnswerText     string                 `json:"answer_text"`
	Classification QuestionClassification `json:"classification"`
}

type BrowserResumeRef struct {
	ResumeVersionID uuid.UUID `json:"resume_version_id"`
	FileName        string    `json:"file_name"`
	FilePath        string    `json:"file_path"`
	SHA256Hash      string    `json:"sha256_hash"`
}

type BrowserSubmissionAuth struct {
	AuthorizationID uuid.UUID `json:"authorization_id"`
	Token           string    `json:"token"`
	ExpiresAt       time.Time `json:"expires_at"`
}

type BrowserTaskResult struct {
	TaskID                   uuid.UUID         `json:"task_id"`
	ApplicationID            uuid.UUID         `json:"application_id"`
	Status                   BrowserTaskStatus `json:"status"`
	InterventionReason       *string           `json:"intervention_reason,omitempty"`
	ATSDetected              string            `json:"ats_detected,omitempty"`
	FilledFields             []string          `json:"filled_fields"`
	UnknownFields            json.RawMessage   `json:"unknown_fields"`
	ResumeUploaded           bool              `json:"resume_uploaded"`
	UploadedFilenameVerified string            `json:"uploaded_filename_verified,omitempty"`
	Submitted                bool              `json:"submitted"`
	ConfirmationRef          *string           `json:"confirmation_ref,omitempty"`
	ConfirmationEvidence     json.RawMessage   `json:"confirmation_evidence"`
	ScreenshotPaths          []string          `json:"screenshot_paths"`
	Logs                     json.RawMessage   `json:"logs"`
	Error                    *string           `json:"error,omitempty"`
	DurationMS               int64             `json:"duration_ms"`
}

type SubmissionAuthorization struct {
	ID                uuid.UUID       `json:"id"`
	ApplicationID     uuid.UUID       `json:"application_id"`
	BrowserTaskID     *uuid.UUID      `json:"browser_task_id,omitempty"`
	AuthorizedBy      string          `json:"authorized_by"`
	AuthorizationType string          `json:"authorization_type"`
	TokenHash         string          `json:"-"`
	ExpiresAt         time.Time       `json:"expires_at"`
	UsedAt            *time.Time      `json:"used_at,omitempty"`
	RevokedAt         *time.Time      `json:"revoked_at,omitempty"`
	PolicySnapshot    json.RawMessage `json:"policy_snapshot"`
	CreatedAt         time.Time       `json:"created_at"`
}

type AuditLog struct {
	ID           uuid.UUID       `json:"id"`
	TenantID     uuid.UUID       `json:"tenant_id,omitempty"`
	ActorType    string          `json:"actor_type"`
	ActorID      string          `json:"actor_id"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   *string         `json:"resource_id,omitempty"`
	RequestID    *string         `json:"request_id,omitempty"`
	IPAddress    *string         `json:"ip_address,omitempty"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    time.Time       `json:"created_at"`
}

type JobFilter struct {
	Location          string
	CompanyID         *uuid.UUID
	Role              string
	MinStipend        *int64
	WorkMode          *WorkMode
	MinScore          *int
	Eligibility       *EligibilityOutcome
	PublicationStatus *PublicationStatus
	Query             string
	SortBy            string
	Order             string
	Limit             int
	Offset            int
}

type ApplicationFilter struct {
	Status    *ApplicationStatus
	CompanyID *uuid.UUID
	Limit     int
	Offset    int
}

type JobStats struct {
	Total        int `json:"total"`
	New24h       int `json:"new_24h"`
	Eligible     int `json:"eligible"`
	HighPriority int `json:"high_priority"`
	NeedsReview  int `json:"needs_review"`
	Rejected     int `json:"rejected"`
}

type ApplicationStats struct {
	Total                  int `json:"total"`
	Prepared               int `json:"prepared"`
	AwaitingApproval       int `json:"awaiting_approval"`
	Approved               int `json:"approved"`
	Submitted              int `json:"submitted"`
	SubmissionFailed       int `json:"submission_failed"`
	NeedsHumanIntervention int `json:"needs_human_intervention"`
	Interview              int `json:"interview"`
	Offer                  int `json:"offer"`
	Rejected               int `json:"rejected"`
	SubmittedToday         int `json:"submitted_today"`
}

type Paginated[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

type ControlStatus struct {
	DatabaseHealthy    bool       `json:"database_healthy"`
	RedisHealthy       bool       `json:"redis_healthy"`
	BrowserWorkerReady bool       `json:"browser_worker_ready"`
	DiscoveryPaused    bool       `json:"discovery_paused"`
	ApplicationsPaused bool       `json:"applications_paused"`
	ApplicationMode    string     `json:"application_mode"`
	DailySubmitted     int        `json:"daily_submitted"`
	DailyLimit         int        `json:"daily_limit"`
	LastScanAt         *time.Time `json:"last_scan_at,omitempty"`
	Alerts             []string   `json:"alerts"`
}

type ActivityItem struct {
	ID         uuid.UUID       `json:"id"`
	Kind       string          `json:"kind"` // application_event | audit_log
	Title      string          `json:"title"`
	Message    string          `json:"message"`
	ResourceID *string         `json:"resource_id,omitempty"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

type ResumeDocument struct {
	ID               uuid.UUID     `json:"id"`
	TenantID         uuid.UUID     `json:"tenant_id"`
	CandidateID      uuid.UUID     `json:"candidate_id"`
	ObjectKey        string        `json:"-"` // Never expose raw storage key publicly
	OriginalFilename string        `json:"original_filename"`
	MimeType         string        `json:"mime_type"`
	FileSizeBytes    int64         `json:"file_size_bytes"`
	SHA256Hash       string        `json:"sha256_hash"`
	ParsingStatus    ParsingStatus `json:"parsing_status"`
	ParsingError     *string       `json:"parsing_error,omitempty"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

type ResumeExtraction struct {
	ID                uuid.UUID        `json:"id"`
	TenantID          uuid.UUID        `json:"tenant_id"`
	ResumeDocumentID  uuid.UUID        `json:"resume_document_id"`
	ModelVersion      string           `json:"model_version"`
	PromptVersion     string           `json:"prompt_version"`
	RawStructuredJSON json.RawMessage  `json:"raw_structured_json"`
	Uncertainties     json.RawMessage  `json:"uncertainties"`
	Status            ExtractionStatus `json:"status"`
	ConfirmedAt       *time.Time       `json:"confirmed_at,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
}

type CandidateSkill struct {
	ID                 uuid.UUID               `json:"id"`
	TenantID           uuid.UUID               `json:"tenant_id"`
	CandidateID        uuid.UUID               `json:"candidate_id"`
	SkillName          string                  `json:"skill_name"`
	Category           string                  `json:"category"`
	Evidence           *string                 `json:"evidence,omitempty"`
	SourceSection      *string                 `json:"source_section,omitempty"`
	EvidenceType       SkillEvidenceType       `json:"evidence_type"`
	Proficiency        string                  `json:"proficiency"`
	Confidence         float64                 `json:"confidence"`
	VerificationStatus SkillVerificationStatus `json:"verification_status"`
	ResumeDocumentID   *uuid.UUID              `json:"resume_document_id,omitempty"`
	CreatedAt          time.Time               `json:"created_at"`
	UpdatedAt          time.Time               `json:"updated_at"`
}

type CandidateProject struct {
	ID                 uuid.UUID               `json:"id"`
	TenantID           uuid.UUID               `json:"tenant_id"`
	CandidateID        uuid.UUID               `json:"candidate_id"`
	Name               string                  `json:"name"`
	Description        *string                 `json:"description,omitempty"`
	TechStack          []string                `json:"tech_stack"`
	URL                *string                 `json:"url,omitempty"`
	VerificationStatus SkillVerificationStatus `json:"verification_status"`
	ResumeDocumentID   *uuid.UUID              `json:"resume_document_id,omitempty"`
	CreatedAt          time.Time               `json:"created_at"`
	UpdatedAt          time.Time               `json:"updated_at"`
}

type CandidateEducation struct {
	ID                 uuid.UUID               `json:"id"`
	TenantID           uuid.UUID               `json:"tenant_id"`
	CandidateID        uuid.UUID               `json:"candidate_id"`
	Institution        string                  `json:"institution"`
	Degree             string                  `json:"degree"`
	FieldOfStudy       *string                 `json:"field_of_study,omitempty"`
	StartYear          *int                    `json:"start_year,omitempty"`
	EndYear            *int                    `json:"end_year,omitempty"`
	GPA                *string                 `json:"gpa,omitempty"`
	VerificationStatus SkillVerificationStatus `json:"verification_status"`
	ResumeDocumentID   *uuid.UUID              `json:"resume_document_id,omitempty"`
	CreatedAt          time.Time               `json:"created_at"`
	UpdatedAt          time.Time               `json:"updated_at"`
}

type CandidateExperience struct {
	ID                 uuid.UUID               `json:"id"`
	TenantID           uuid.UUID               `json:"tenant_id"`
	CandidateID        uuid.UUID               `json:"candidate_id"`
	Company            string                  `json:"company"`
	Role               string                  `json:"role"`
	StartDate          *string                 `json:"start_date,omitempty"`
	EndDate            *string                 `json:"end_date,omitempty"`
	Highlights         []string                `json:"highlights"`
	VerificationStatus SkillVerificationStatus `json:"verification_status"`
	ResumeDocumentID   *uuid.UUID              `json:"resume_document_id,omitempty"`
	CreatedAt          time.Time               `json:"created_at"`
	UpdatedAt          time.Time               `json:"updated_at"`
}

type AccountExport struct {
	ExportedAt   time.Time             `json:"exported_at"`
	User         User                  `json:"user"`
	Tenant       Tenant                `json:"tenant"`
	Profile      *CandidateProfile     `json:"profile,omitempty"`
	Preferences  *Preferences          `json:"preferences,omitempty"`
	Skills       []CandidateSkill      `json:"skills"`
	Projects     []CandidateProject    `json:"projects"`
	Education    []CandidateEducation  `json:"education"`
	Experience   []CandidateExperience `json:"experience"`
	Resumes      []ResumeVersion       `json:"resumes"`
	Applications []Application         `json:"applications"`
}
