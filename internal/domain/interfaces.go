package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Store aggregates all persistence repositories and transactional execution.
type Store interface {
	WithTx(ctx context.Context, fn func(Store) error) error
	Ping(ctx context.Context) error

	Auth() AuthStore
	Tenants() TenantStore
	Onboarding() OnboardingStore
	Candidates() CandidateStore
	Resumes() ResumeStore
	Companies() CompanyStore
	Jobs() JobStore
	Assessments() AssessmentStore
	Applications() ApplicationStore
	BrowserTasks() BrowserTaskStore
	Audit() AuditStore
}

type AuthStore interface {
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*User, error)
	CreateUser(ctx context.Context, user *User) error
	UpdateUser(ctx context.Context, user *User) error
	SoftDeleteUser(ctx context.Context, id uuid.UUID) error
	CreateSession(ctx context.Context, sess *AuthSession) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*AuthSession, error)
	RevokeSession(ctx context.Context, tokenHash string) error
	RevokeAllUserSessions(ctx context.Context, userID uuid.UUID) error
}

type TenantStore interface {
	CreateTenant(ctx context.Context, tenant *Tenant) error
	GetTenant(ctx context.Context, tenantID uuid.UUID) (*Tenant, error)
	CreateMembership(ctx context.Context, membership *TenantMembership) error
	GetUserPrimaryTenant(ctx context.Context, userID uuid.UUID) (*Tenant, *TenantMembership, error)
	CreateEmailVerificationToken(ctx context.Context, tok *VerificationToken) error
	ConsumeEmailVerificationToken(ctx context.Context, tokenHash string) (*User, error)
	CreatePasswordResetToken(ctx context.Context, tok *VerificationToken) error
	ConsumePasswordResetToken(ctx context.Context, tokenHash string, newPasswordHash string) (*User, error)
	ExportTenantData(ctx context.Context, tenantID, userID uuid.UUID) (*AccountExport, []string, error)
	DeleteTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error)
}

type OnboardingStore interface {
	CreateResumeDocument(ctx context.Context, doc *ResumeDocument) error
	GetResumeDocument(ctx context.Context, tenantID, docID uuid.UUID) (*ResumeDocument, error)
	UpdateResumeDocumentStatus(ctx context.Context, tenantID, docID uuid.UUID, status ParsingStatus, parsingErr *string) error
	ListResumeDocuments(ctx context.Context, tenantID, candidateID uuid.UUID) ([]ResumeDocument, error)

	CreateResumeExtraction(ctx context.Context, ext *ResumeExtraction) error
	GetLatestResumeExtraction(ctx context.Context, tenantID, docID uuid.UUID) (*ResumeExtraction, error)
	GetLatestCandidateExtraction(ctx context.Context, tenantID, candidateID uuid.UUID) (*ResumeExtraction, error)
	ConfirmResumeExtraction(ctx context.Context, tenantID, extID uuid.UUID) error

	ListSkills(ctx context.Context, tenantID, candidateID uuid.UUID, status *SkillVerificationStatus) ([]CandidateSkill, error)
	UpsertSkill(ctx context.Context, skill *CandidateSkill) error
	UpdateSkillStatus(ctx context.Context, tenantID, candidateID, skillID uuid.UUID, status SkillVerificationStatus) error
	DeleteSkill(ctx context.Context, tenantID, candidateID, skillID uuid.UUID) error

	ListProjects(ctx context.Context, tenantID, candidateID uuid.UUID, status *SkillVerificationStatus) ([]CandidateProject, error)
	CreateProject(ctx context.Context, proj *CandidateProject) error
	UpdateProjectStatus(ctx context.Context, tenantID, candidateID, projID uuid.UUID, status SkillVerificationStatus) error

	ListEducation(ctx context.Context, tenantID, candidateID uuid.UUID, status *SkillVerificationStatus) ([]CandidateEducation, error)
	CreateEducation(ctx context.Context, edu *CandidateEducation) error
	UpdateEducationStatus(ctx context.Context, tenantID, candidateID, eduID uuid.UUID, status SkillVerificationStatus) error

	ListExperience(ctx context.Context, tenantID, candidateID uuid.UUID, status *SkillVerificationStatus) ([]CandidateExperience, error)
	CreateExperience(ctx context.Context, exp *CandidateExperience) error
	UpdateExperienceStatus(ctx context.Context, tenantID, candidateID, expID uuid.UUID, status SkillVerificationStatus) error
}

// ObjectStorage abstracts private resume object persistence (local filesystem or S3/MinIO).
type ObjectStorage interface {
	PutObject(ctx context.Context, key string, contentType string, data []byte) error
	GetObject(ctx context.Context, key string) ([]byte, error)
	DeleteObject(ctx context.Context, key string) error
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

type CandidateStore interface {
	GetPrimaryProfile(ctx context.Context) (*CandidateProfile, error)
	UpsertProfile(ctx context.Context, profile *CandidateProfile) error
	GetPreferences(ctx context.Context, candidateID uuid.UUID) (*Preferences, error)
	UpsertPreferences(ctx context.Context, prefs *Preferences) error
	ListFacts(ctx context.Context, candidateID uuid.UUID, category *FactCategory, status *FactVerificationStatus) ([]CandidateFact, error)
	CreateFact(ctx context.Context, fact *CandidateFact) error
	UpdateFact(ctx context.Context, fact *CandidateFact) error
	DeleteFact(ctx context.Context, candidateID, factID uuid.UUID) error
}

type ResumeStore interface {
	ListResumes(ctx context.Context, candidateID uuid.UUID) ([]ResumeVersion, error)
	GetResume(ctx context.Context, id uuid.UUID) (*ResumeVersion, error)
	CreateResume(ctx context.Context, resume *ResumeVersion) error
	UpdateResume(ctx context.Context, resume *ResumeVersion) error
	SetDefaultResume(ctx context.Context, candidateID, resumeID uuid.UUID) error
	ArchiveResume(ctx context.Context, candidateID, resumeID uuid.UUID) error
}

type CompanyStore interface {
	ListCompanies(ctx context.Context) ([]Company, error)
	ListEnabledDueForScan(ctx context.Context) ([]Company, error)
	GetCompany(ctx context.Context, id uuid.UUID) (*Company, error)
	CreateCompany(ctx context.Context, company *Company) error
	UpdateCompany(ctx context.Context, company *Company) error
	DeleteCompany(ctx context.Context, id uuid.UUID) error
	RecordScanResult(ctx context.Context, id uuid.UUID, scanErr *string) error
}

type JobStore interface {
	UpsertJobFromSource(ctx context.Context, source *JobSource, job *Job) (*Job, bool, error)
	ListJobs(ctx context.Context, candidateID *uuid.UUID, filter JobFilter) ([]JobWithAssessment, int, error)
	GetJob(ctx context.Context, candidateID *uuid.UUID, id uuid.UUID) (*JobWithAssessment, error)
	GetJobStats(ctx context.Context, candidateID *uuid.UUID) (*JobStats, error)
	MarkRemovedMissingSources(ctx context.Context, companyID uuid.UUID, sourceType string, activeExternalIDs []string) (int, error)
}

type AssessmentStore interface {
	GetCurrentAssessment(ctx context.Context, jobID, candidateID uuid.UUID) (*JobAssessment, error)
	GetByInputHash(ctx context.Context, jobID, candidateID uuid.UUID, inputHash string) (*JobAssessment, error)
	SaveAssessment(ctx context.Context, assessment *JobAssessment) error
}

type ApplicationStore interface {
	ListApplications(ctx context.Context, candidateID uuid.UUID, filter ApplicationFilter) ([]Application, int, error)
	GetApplication(ctx context.Context, id uuid.UUID) (*Application, error)
	GetApplicationByJobCandidate(ctx context.Context, jobID, candidateID uuid.UUID) (*Application, error)
	CreateApplication(ctx context.Context, app *Application) error
	UpdateApplication(ctx context.Context, app *Application) error
	GetApplicationStats(ctx context.Context, candidateID uuid.UUID) (*ApplicationStats, error)

	ListAnswers(ctx context.Context, applicationID uuid.UUID) ([]ApplicationAnswer, error)
	ListBankAnswers(ctx context.Context, candidateID uuid.UUID) ([]ApplicationAnswer, error)
	UpsertAnswer(ctx context.Context, ans *ApplicationAnswer) error

	AppendEvent(ctx context.Context, event *ApplicationEvent) error
	ListEvents(ctx context.Context, applicationID uuid.UUID) ([]ApplicationEvent, error)

	CreateSubmissionAuthorization(ctx context.Context, authz *SubmissionAuthorization) error
	GetValidAuthorization(ctx context.Context, applicationID uuid.UUID, tokenHash string) (*SubmissionAuthorization, error)
	MarkAuthorizationUsed(ctx context.Context, authzID uuid.UUID) error
}

type BrowserTaskStore interface {
	CreateTask(ctx context.Context, task *BrowserTask) error
	GetTask(ctx context.Context, id uuid.UUID) (*BrowserTask, error)
	GetLatestForApplication(ctx context.Context, applicationID uuid.UUID) (*BrowserTask, error)
	UpdateTaskResult(ctx context.Context, task *BrowserTask) error
}

type AuditStore interface {
	Record(ctx context.Context, entry *AuditLog) error
	ListRecent(ctx context.Context, limit int) ([]AuditLog, error)
}

// JobSourceAdapter fetches and normalizes postings from an ATS or career page.
type JobSourceAdapter interface {
	Type() ATSType
	FetchJobs(ctx context.Context, company Company) ([]DiscoveredJob, error)
}

type DiscoveredJob struct {
	Source JobSource
	Job    Job
}

// TaskEnqueuer abstracts Asynq task dispatch.
type TaskEnqueuer interface {
	EnqueueScanAll(ctx context.Context, triggeredBy, requestID string) error
	EnqueueScanCompany(ctx context.Context, companyID uuid.UUID, force bool, requestID string) error
	EnqueueAssessJob(ctx context.Context, jobID, candidateID uuid.UUID, force bool) error
	EnqueuePrepareApplication(ctx context.Context, jobID, candidateID uuid.UUID, regenerate bool) error
	EnqueueBrowserExecution(ctx context.Context, browserTaskID, applicationID uuid.UUID, idempotencyKey string) error
	EnqueueApplicationVerify(ctx context.Context, applicationID, browserTaskID uuid.UUID) error
	EnqueueResumeExtract(ctx context.Context, tenantID, candidateID, resumeDocumentID uuid.UUID) error
}

// LLMClient abstracts structured JSON generation with explicit schema and timeout controls.
type LLMClient interface {
	ModelVersion() string
	GenerateJSON(ctx context.Context, systemPrompt string, userContent string, jsonSchema json.RawMessage) (json.RawMessage, error)
}

// BrowserExecutor invokes the separate Playwright browser worker.
type BrowserExecutor interface {
	Execute(ctx context.Context, req BrowserTaskRequest) (*BrowserTaskResult, error)
	Health(ctx context.Context) error
}
