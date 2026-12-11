package domain

// ATSType identifies supported applicant tracking systems or career pages.
type ATSType string

const (
	ATSGreenhouse  ATSType = "greenhouse"
	ATSLever       ATSType = "lever"
	ATSAshby       ATSType = "ashby"
	ATSGeneric     ATSType = "generic"
	ATSUnsupported ATSType = "unsupported"
)

// CompanyTier categorizes preferred employer types.
type CompanyTier string

const (
	CompanyTierEstablishedTech CompanyTier = "established_tech"
	CompanyTierMidSized        CompanyTier = "mid_sized"
	CompanyTierCredibleStartup CompanyTier = "credible_startup"
	CompanyTierOther           CompanyTier = "other"
)

// WorkMode represents job work arrangement.
type WorkMode string

const (
	WorkModeRemote  WorkMode = "remote"
	WorkModeOnsite  WorkMode = "onsite"
	WorkModeHybrid  WorkMode = "hybrid"
	WorkModeUnknown WorkMode = "unknown"
)

// JobType represents employment classification.
type JobType string

const (
	JobTypeInternship JobType = "internship"
	JobTypeFullTime   JobType = "full_time"
	JobTypePartTime   JobType = "part_time"
	JobTypeContract   JobType = "contract"
	JobTypeUnknown    JobType = "unknown"
)

// StipendPeriod represents compensation interval.
type StipendPeriod string

const (
	StipendMonthly     StipendPeriod = "monthly"
	StipendAnnually    StipendPeriod = "annually"
	StipendHourly      StipendPeriod = "hourly"
	StipendUnpaid      StipendPeriod = "unpaid"
	StipendUnspecified StipendPeriod = "unspecified"
)

// PublicationStatus indicates whether a job posting is currently open.
type PublicationStatus string

const (
	PubStatusActive  PublicationStatus = "active"
	PubStatusClosed  PublicationStatus = "closed"
	PubStatusExpired PublicationStatus = "expired"
	PubStatusRemoved PublicationStatus = "removed"
	PubStatusUnknown PublicationStatus = "unknown"
)

// VerificationStatus tracks freshness verification of a job listing.
type VerificationStatus string

const (
	VerificationVerified    VerificationStatus = "verified"
	VerificationStale       VerificationStatus = "stale"
	VerificationUnverified  VerificationStatus = "unverified"
	VerificationUnsupported VerificationStatus = "unsupported"
)

// EligibilityOutcome is the result of deterministic + LLM eligibility checks.
type EligibilityOutcome string

const (
	EligibilityPass        EligibilityOutcome = "PASS"
	EligibilityFail        EligibilityOutcome = "FAIL"
	EligibilityUnknown     EligibilityOutcome = "UNKNOWN"
	EligibilityNeedsReview EligibilityOutcome = "NEEDS_REVIEW"
)

// Priority ranks eligible opportunities.
type Priority string

const (
	PriorityHigh     Priority = "HIGH"
	PriorityMedium   Priority = "MEDIUM"
	PriorityLow      Priority = "LOW"
	PriorityExcluded Priority = "EXCLUDED"
)

// ExecutionMode controls browser automation authority.
type ExecutionMode string

const (
	ModeMonitor  ExecutionMode = "MONITOR"
	ModeAssisted ExecutionMode = "ASSISTED"
	ModeAuto     ExecutionMode = "AUTO"
)

// FactCategory groups candidate facts.
type FactCategory string

const (
	FactEducation           FactCategory = "education"
	FactDegree              FactCategory = "degree"
	FactGraduationYear      FactCategory = "graduation_year"
	FactSkill               FactCategory = "skill"
	FactTechnicalExperience FactCategory = "technical_experience"
	FactProject             FactCategory = "project"
	FactEmployment          FactCategory = "employment"
	FactCertification       FactCategory = "certification"
	FactAchievement         FactCategory = "achievement"
	FactPersonalInfo        FactCategory = "personal_info"
	FactAnswerBank          FactCategory = "answer_bank"
)

// FactVerificationStatus distinguishes verified facts from unverified drafts.
type FactVerificationStatus string

const (
	FactVerified   FactVerificationStatus = "verified"
	FactUnverified FactVerificationStatus = "unverified"
	FactDisputed   FactVerificationStatus = "disputed"
)

// SkillProficiency differentiates how deeply a candidate knows a skill.
type SkillProficiency string

const (
	ProficiencyUsedInProject          SkillProficiency = "used_in_project"
	ProficiencyFamiliar               SkillProficiency = "familiar"
	ProficiencyCurrentlyLearning      SkillProficiency = "currently_learning"
	ProficiencyStrongWorkingKnowledge SkillProficiency = "strong_working_knowledge"
	ProficiencyProfessionalExperience SkillProficiency = "professional_experience"
)

// ResumeSpecialization categorizes tailored resume versions.
type ResumeSpecialization string

const (
	ResumeSoftwareEng ResumeSpecialization = "software_engineering"
	ResumeBackendEng  ResumeSpecialization = "backend_engineering"
	ResumeDevOpsSRE   ResumeSpecialization = "devops_sre_infra"
	ResumeGeneral     ResumeSpecialization = "general"
)

// QuestionClassification governs whether an answer can proceed automatically.
type QuestionClassification string

const (
	ClassKnown     QuestionClassification = "KNOWN"
	ClassApproved  QuestionClassification = "APPROVED"
	ClassDraft     QuestionClassification = "DRAFT"
	ClassUnknown   QuestionClassification = "UNKNOWN"
	ClassSensitive QuestionClassification = "SENSITIVE"
	ClassLegal     QuestionClassification = "LEGAL"
	ClassManual    QuestionClassification = "MANUAL"
)

// CanAutoProceed returns true only for KNOWN and APPROVED answers.
func (c QuestionClassification) CanAutoProceed() bool {
	return c == ClassKnown || c == ClassApproved
}

// ApplicationStatus represents the strict application state machine.
type ApplicationStatus string

const (
	AppStatusPrepared               ApplicationStatus = "PREPARED"
	AppStatusAwaitingApproval       ApplicationStatus = "AWAITING_APPROVAL"
	AppStatusApproved               ApplicationStatus = "APPROVED"
	AppStatusRejected               ApplicationStatus = "REJECTED"
	AppStatusBrowserQueued          ApplicationStatus = "BROWSER_QUEUED"
	AppStatusBrowserRunning         ApplicationStatus = "BROWSER_RUNNING"
	AppStatusNeedsHumanIntervention ApplicationStatus = "NEEDS_HUMAN_INTERVENTION"
	AppStatusSubmitted              ApplicationStatus = "SUBMITTED"
	AppStatusSubmissionFailed       ApplicationStatus = "SUBMISSION_FAILED"
	AppStatusInterview              ApplicationStatus = "INTERVIEW"
	AppStatusOffer                  ApplicationStatus = "OFFER"
	AppStatusOutcomeRejected        ApplicationStatus = "OUTCOME_REJECTED"
	AppStatusWithdrawn              ApplicationStatus = "WITHDRAWN"
)

var allowedAppTransitions = map[ApplicationStatus]map[ApplicationStatus]bool{
	AppStatusPrepared: {
		AppStatusAwaitingApproval: true,
		AppStatusApproved:         true,
		AppStatusRejected:         true,
		AppStatusWithdrawn:        true,
	},
	AppStatusAwaitingApproval: {
		AppStatusApproved:  true,
		AppStatusRejected:  true,
		AppStatusPrepared:  true,
		AppStatusWithdrawn: true,
	},
	AppStatusApproved: {
		AppStatusBrowserQueued:          true,
		AppStatusNeedsHumanIntervention: true,
		AppStatusRejected:               true,
		AppStatusWithdrawn:              true,
	},
	AppStatusBrowserQueued: {
		AppStatusBrowserRunning:         true,
		AppStatusNeedsHumanIntervention: true,
		AppStatusSubmissionFailed:       true,
		AppStatusWithdrawn:              true,
	},
	AppStatusBrowserRunning: {
		AppStatusSubmitted:              true,
		AppStatusSubmissionFailed:       true,
		AppStatusNeedsHumanIntervention: true,
		AppStatusAwaitingApproval:       true,
	},
	AppStatusNeedsHumanIntervention: {
		AppStatusAwaitingApproval: true,
		AppStatusApproved:         true,
		AppStatusSubmitted:        true,
		AppStatusSubmissionFailed: true,
		AppStatusWithdrawn:        true,
	},
	AppStatusSubmissionFailed: {
		AppStatusAwaitingApproval: true,
		AppStatusApproved:         true,
		AppStatusWithdrawn:        true,
	},
	AppStatusSubmitted: {
		AppStatusInterview:       true,
		AppStatusOffer:           true,
		AppStatusOutcomeRejected: true,
		AppStatusWithdrawn:       true,
	},
	AppStatusInterview: {
		AppStatusOffer:           true,
		AppStatusOutcomeRejected: true,
		AppStatusWithdrawn:       true,
	},
}

// CanTransitionApplication enforces valid application state transitions.
func CanTransitionApplication(from, to ApplicationStatus) bool {
	next, ok := allowedAppTransitions[from]
	if !ok {
		return false
	}
	return next[to]
}

// BrowserTaskStatus tracks Playwright worker execution.
type BrowserTaskStatus string

const (
	BrowserTaskPending           BrowserTaskStatus = "PENDING"
	BrowserTaskRunning           BrowserTaskStatus = "RUNNING"
	BrowserTaskPausedAssisted    BrowserTaskStatus = "PAUSED_ASSISTED"
	BrowserTaskNeedsIntervention BrowserTaskStatus = "NEEDS_INTERVENTION"
	BrowserTaskCompleted         BrowserTaskStatus = "COMPLETED"
	BrowserTaskFailed            BrowserTaskStatus = "FAILED"
	BrowserTaskExpired           BrowserTaskStatus = "EXPIRED"
	BrowserTaskCancelled         BrowserTaskStatus = "CANCELLED"
)

// ParsingStatus tracks asynchronous resume document parsing & extraction.
type ParsingStatus string

const (
	ParsingPending    ParsingStatus = "PENDING"
	ParsingProcessing ParsingStatus = "PROCESSING"
	ParsingExtracted  ParsingStatus = "EXTRACTED"
	ParsingFailed     ParsingStatus = "FAILED"
)

// ExtractionStatus tracks user confirmation of AI-extracted resume data.
type ExtractionStatus string

const (
	ExtractionPendingConfirmation ExtractionStatus = "PENDING_CONFIRMATION"
	ExtractionConfirmed           ExtractionStatus = "CONFIRMED"
	ExtractionSuperseded          ExtractionStatus = "SUPERSEDED"
)

// SkillEvidenceType classifies how a skill claim is supported.
type SkillEvidenceType string

const (
	EvidenceExplicitMention        SkillEvidenceType = "EXPLICIT_MENTION"
	EvidenceProjectExperience      SkillEvidenceType = "PROJECT_EXPERIENCE"
	EvidenceProfessionalEmployment SkillEvidenceType = "PROFESSIONAL_EMPLOYMENT"
	EvidenceCoursework             SkillEvidenceType = "COURSEWORK"
	EvidenceLearning               SkillEvidenceType = "LEARNING"
	EvidenceInferredLimited        SkillEvidenceType = "INFERRED_LIMITED"
)

// SkillVerificationStatus gates AI-extracted items before application use.
type SkillVerificationStatus string

const (
	VerificationPendingConfirmation SkillVerificationStatus = "PENDING_CONFIRMATION"
	VerificationConfirmed           SkillVerificationStatus = "CONFIRMED"
	VerificationRejected            SkillVerificationStatus = "REJECTED"
)
