package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/evaluation/eligibility"
	"github.com/devansh/internpilot/internal/evaluation/llm"
	"github.com/devansh/internpilot/internal/evaluation/scoring"
	"github.com/google/uuid"
)

const AssessmentVersion = "eval-v1"

// EvidenceEntry records structured audit evidence for a JobAssessment.
type EvidenceEntry struct {
	Category string `json:"category"`
	Detail   string `json:"detail"`
	Source   string `json:"source"`
}

// Service orchestrates deterministic eligibility, LLM extraction, scoring, and assessment caching.
type Service struct {
	store     domain.Store
	llmClient domain.LLMClient
	extractor *llm.Extractor
	nowFn     func() time.Time
}

// NewService creates an evaluation Service backed by store and an optional domain.LLMClient.
func NewService(store domain.Store, llmClient domain.LLMClient) *Service {
	return &Service{
		store:     store,
		llmClient: llmClient,
		extractor: llm.NewExtractor(llmClient, 15*time.Second),
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

// AssessJob evaluates a job posting for a candidate, honoring input_hash caching unless force=true.
func (s *Service) AssessJob(ctx context.Context, jobID, candidateID uuid.UUID, force bool) (*domain.JobAssessment, error) {
	if s.store == nil {
		return nil, fmt.Errorf("%w: store is required", domain.ErrInvalidInput)
	}

	jobWith, err := s.store.Jobs().GetJob(ctx, &candidateID, jobID)
	if err != nil {
		return nil, fmt.Errorf("fetch job: %w", err)
	}

	profile, err := s.store.Candidates().GetPrimaryProfile(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch candidate profile: %w", err)
	}
	if profile.ID != candidateID {
		return nil, fmt.Errorf("%w: candidate profile %s not found", domain.ErrNotFound, candidateID)
	}

	prefs, err := s.store.Candidates().GetPreferences(ctx, candidateID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			prefs = &domain.Preferences{
				CandidateID:         candidateID,
				StipendCurrency:     "INR",
				CurrentAcademicYear: profile.CurrentAcademicYear,
				MinRelevanceScore:   60,
				ApplicationMode:     domain.ModeAssisted,
			}
		} else {
			return nil, fmt.Errorf("fetch candidate preferences: %w", err)
		}
	}

	facts, err := s.store.Candidates().ListFacts(ctx, candidateID, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch candidate facts: %w", err)
	}

	company, err := s.store.Companies().GetCompany(ctx, jobWith.Job.CompanyID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, fmt.Errorf("fetch company: %w", err)
	}

	modelVersion := ""
	if s.llmClient != nil {
		modelVersion = s.llmClient.ModelVersion()
	}

	inputHash := ComputeInputHash(jobWith.Job, *profile, *prefs, facts, modelVersion, llm.PromptVersion)
	if !force {
		cached, err := s.store.Assessments().GetByInputHash(ctx, jobID, candidateID, inputHash)
		if err == nil && cached != nil {
			if !cached.IsCurrent {
				cached.IsCurrent = true
				if saveErr := s.store.Assessments().SaveAssessment(ctx, cached); saveErr != nil {
					return nil, fmt.Errorf("promote cached assessment: %w", saveErr)
				}
			}
			return cached, nil
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("check cached assessment: %w", err)
		}
	}

	llmRes := s.extractor.Extract(ctx, jobWith.Job)
	assessment := EvaluateInMemory(s.nowFn(), jobWith.Job, company, *profile, *prefs, facts, llmRes)
	assessment.InputHash = inputHash

	if err := s.store.Assessments().SaveAssessment(ctx, assessment); err != nil {
		return nil, fmt.Errorf("save assessment: %w", err)
	}
	return assessment, nil
}

// EvaluateInMemory executes the full deterministic eligibility + scoring pipeline without database I/O.
func EvaluateInMemory(
	now time.Time,
	job domain.Job,
	company *domain.Company,
	profile domain.CandidateProfile,
	prefs domain.Preferences,
	facts []domain.CandidateFact,
	llmRes llm.ExtractionResult,
) *domain.JobAssessment {
	// Deterministic eligibility ALWAYS runs independently of LLM output.
	eligRes := eligibility.Evaluate(now, job, profile, prefs, facts)

	// Guard against prompt injection: never feed tainted LLM extractions into scoring.
	var safeExtracted *llm.ExtractedJobData
	if llmRes.Data != nil && !llmRes.PromptInjectionDetected {
		safeExtracted = llmRes.Data
	}

	// LLM can surface an additional graduate-only restriction, but can NEVER relax FAIL or UNKNOWN into PASS.
	if safeExtracted != nil && safeExtracted.GraduateOnly && eligRes.Outcome != domain.EligibilityFail {
		eligRes.Outcome = domain.EligibilityFail
		eligRes.RejectionReasons = append(eligRes.RejectionReasons, "degree: LLM extraction detected graduate-only restriction")
		eligRes.Checks = append(eligRes.Checks, domain.RequirementCheck{
			Rule:    "llm_graduate_restriction",
			Outcome: domain.EligibilityFail,
			Reason:  "LLM extraction detected graduate-only restriction",
		})
	}

	scoreRes := scoring.ComputeScore(job, company, profile, prefs, facts, eligRes.Outcome, safeExtracted)

	evidence := make([]EvidenceEntry, 0, len(eligRes.Checks)+2)
	for _, chk := range eligRes.Checks {
		if chk.Evidence != "" || chk.Outcome != domain.EligibilityPass {
			evidence = append(evidence, EvidenceEntry{
				Category: chk.Rule,
				Detail:   fmt.Sprintf("[%s] %s", chk.Outcome, chk.Reason),
				Source:   "deterministic_engine",
			})
		}
	}
	if llmRes.PromptInjectionDetected {
		evidence = append(evidence, EvidenceEntry{
			Category: "security",
			Detail:   "Prompt injection signature detected in untrusted job description; LLM extraction ignored for scoring.",
			Source:   "prompt_guard",
		})
	}
	if eligRes.NormalizedStipend != nil {
		evidence = append(evidence, EvidenceEntry{
			Category: "stipend_normalized",
			Detail:   fmt.Sprintf("%d %s/month", *eligRes.NormalizedStipend, prefs.StipendCurrency),
			Source:   "stipend_normalizer",
		})
	}

	evidenceRaw, _ := json.Marshal(evidence)
	llmRaw, _ := json.Marshal(llmRes)

	confidence := computeConfidence(eligRes, llmRes)
	var modelVerPtr, promptVerPtr *string
	if llmRes.ModelVersion != "" {
		mv := llmRes.ModelVersion
		modelVerPtr = &mv
	}
	if llmRes.PromptVersion != "" {
		pv := llmRes.PromptVersion
		promptVerPtr = &pv
	}

	return &domain.JobAssessment{
		ID:                 uuid.New(),
		JobID:              job.ID,
		CandidateID:        profile.ID,
		AssessmentVersion:  AssessmentVersion,
		InputHash:          ComputeInputHash(job, profile, prefs, facts, llmRes.ModelVersion, llmRes.PromptVersion),
		EligibilityOutcome: eligRes.Outcome,
		RequirementChecks:  eligRes.Checks,
		MatchScore:         scoreRes.TotalScore,
		ScoreBreakdown:     scoreRes.Breakdown,
		Priority:           scoreRes.Priority,
		MatchedSkills:      scoreRes.MatchedSkills,
		MissingSkills:      scoreRes.MissingSkills,
		CandidateStrengths: scoreRes.CandidateStrengths,
		RejectionReasons:   eligRes.RejectionReasons,
		UnknownConditions:  eligRes.UnknownConditions,
		Evidence:           evidenceRaw,
		LLMExtraction:      llmRaw,
		Confidence:         confidence,
		ModelVersion:       modelVerPtr,
		PromptVersion:      promptVerPtr,
		IsCurrent:          true,
	}
}

// ComputeInputHash builds a canonical SHA-256 cache key across job, candidate, preferences, facts, and versions.
func ComputeInputHash(
	job domain.Job,
	profile domain.CandidateProfile,
	prefs domain.Preferences,
	facts []domain.CandidateFact,
	modelVersion, promptVersion string,
) string {
	sortedFacts := make([]string, 0, len(facts))
	for _, f := range facts {
		prof := ""
		if f.Proficiency != nil {
			prof = string(*f.Proficiency)
		}
		sortedFacts = append(sortedFacts, fmt.Sprintf("%s|%s|%s|%s|%s", f.Category, f.FactKey, f.FactValue, prof, f.VerificationStatus))
	}
	sort.Strings(sortedFacts)

	payload := struct {
		AssessmentVersion string                   `json:"assessment_version"`
		ModelVersion      string                   `json:"model_version"`
		PromptVersion     string                   `json:"prompt_version"`
		JobID             uuid.UUID                `json:"job_id"`
		JobContentHash    string                   `json:"job_content_hash"`
		JobPubStatus      domain.PublicationStatus `json:"job_pub_status"`
		ProfileYear       int                      `json:"profile_year"`
		ProfileGradYear   int                      `json:"profile_grad_year"`
		ProfileLocation   string                   `json:"profile_location"`
		ProfileSkills     []string                 `json:"profile_skills"`
		Preferences       domain.Preferences       `json:"preferences"`
		Facts             []string                 `json:"facts"`
	}{
		AssessmentVersion: AssessmentVersion,
		ModelVersion:      modelVersion,
		PromptVersion:     promptVersion,
		JobID:             job.ID,
		JobContentHash:    job.ContentHash,
		JobPubStatus:      job.PublicationStatus,
		ProfileYear:       profile.CurrentAcademicYear,
		ProfileGradYear:   profile.ExpectedGraduationYear,
		ProfileLocation:   profile.Location,
		ProfileSkills:     profile.Skills,
		Preferences:       prefs,
		Facts:             sortedFacts,
	}

	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func computeConfidence(eligRes eligibility.Result, llmRes llm.ExtractionResult) float64 {
	base := 0.90
	if len(eligRes.UnknownConditions) > 0 {
		penalty := float64(len(eligRes.UnknownConditions)) * 0.12
		if penalty > 0.50 {
			penalty = 0.50
		}
		base -= penalty
	}
	if llmRes.PromptInjectionDetected {
		base -= 0.15
	}
	if llmRes.Data != nil && !llmRes.PromptInjectionDetected {
		base = (base*0.7 + llmRes.Data.Confidence*0.3)
	}
	if base < 0.1 {
		base = 0.1
	}
	if base > 1.0 {
		base = 1.0
	}
	return float64(int(base*100+0.5)) / 100.0
}
