package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type assessmentStore struct {
	store *PGStore
	db    DBTX
}

var _ domain.AssessmentStore = (*assessmentStore)(nil)

func (s *assessmentStore) GetCurrentAssessment(ctx context.Context, jobID, candidateID uuid.UUID) (*domain.JobAssessment, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, job_id, candidate_id, assessment_version, input_hash,
		       eligibility_outcome, requirement_checks, match_score, score_breakdown, priority,
		       matched_skills, missing_skills, candidate_strengths, rejection_reasons, unknown_conditions,
		       evidence, llm_extraction, confidence, model_version, prompt_version,
		       is_current, created_at, updated_at
		FROM job_assessments
		WHERE job_id = $1 AND candidate_id = $2 AND is_current = true
	`, jobID, candidateID)
	a, err := scanAssessmentRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return a, nil
}

func (s *assessmentStore) GetByInputHash(ctx context.Context, jobID, candidateID uuid.UUID, inputHash string) (*domain.JobAssessment, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, job_id, candidate_id, assessment_version, input_hash,
		       eligibility_outcome, requirement_checks, match_score, score_breakdown, priority,
		       matched_skills, missing_skills, candidate_strengths, rejection_reasons, unknown_conditions,
		       evidence, llm_extraction, confidence, model_version, prompt_version,
		       is_current, created_at, updated_at
		FROM job_assessments
		WHERE job_id = $1 AND candidate_id = $2 AND input_hash = $3
	`, jobID, candidateID, inputHash)
	a, err := scanAssessmentRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return a, nil
}

func (s *assessmentStore) SaveAssessment(ctx context.Context, assessment *domain.JobAssessment) error {
	if assessment == nil {
		return fmt.Errorf("%w: assessment must not be nil", domain.ErrInvalidInput)
	}
	if assessment.RequirementChecks == nil {
		assessment.RequirementChecks = []domain.RequirementCheck{}
	}
	reqChecksRaw, err := json.Marshal(assessment.RequirementChecks)
	if err != nil {
		return fmt.Errorf("%w: marshal requirement_checks: %v", domain.ErrInvalidInput, err)
	}
	breakdownRaw, err := json.Marshal(assessment.ScoreBreakdown)
	if err != nil {
		return fmt.Errorf("%w: marshal score_breakdown: %v", domain.ErrInvalidInput, err)
	}
	assessment.MatchedSkills = nonNilStrings(assessment.MatchedSkills)
	assessment.MissingSkills = nonNilStrings(assessment.MissingSkills)
	assessment.CandidateStrengths = nonNilStrings(assessment.CandidateStrengths)
	assessment.RejectionReasons = nonNilStrings(assessment.RejectionReasons)
	assessment.UnknownConditions = nonNilStrings(assessment.UnknownConditions)
	assessment.Evidence = defaultJSON(assessment.Evidence, "[]")
	assessment.LLMExtraction = defaultJSON(assessment.LLMExtraction, "{}")
	if assessment.Priority == "" {
		assessment.Priority = domain.PriorityLow
	}

	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		if assessment.ID == uuid.Nil {
			assessment.ID = uuid.New()
		}
		if assessment.IsCurrent {
			if _, err := txDB.Exec(ctx, `
				UPDATE job_assessments
				SET is_current = false, updated_at = now()
				WHERE job_id = $1 AND candidate_id = $2 AND is_current = true AND input_hash <> $3
			`, assessment.JobID, assessment.CandidateID, assessment.InputHash); err != nil {
				return mapDBError(err)
			}
		}

		err := txDB.QueryRow(ctx, `
			INSERT INTO job_assessments (
				id, job_id, candidate_id, assessment_version, input_hash,
				eligibility_outcome, requirement_checks, match_score, score_breakdown, priority,
				matched_skills, missing_skills, candidate_strengths, rejection_reasons, unknown_conditions,
				evidence, llm_extraction, confidence, model_version, prompt_version, is_current
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10,
				$11, $12, $13, $14, $15,
				$16, $17, $18, $19, $20, $21
			)
			ON CONFLICT (job_id, candidate_id, input_hash) DO UPDATE SET
				assessment_version = EXCLUDED.assessment_version,
				eligibility_outcome = EXCLUDED.eligibility_outcome,
				requirement_checks = EXCLUDED.requirement_checks,
				match_score = EXCLUDED.match_score,
				score_breakdown = EXCLUDED.score_breakdown,
				priority = EXCLUDED.priority,
				matched_skills = EXCLUDED.matched_skills,
				missing_skills = EXCLUDED.missing_skills,
				candidate_strengths = EXCLUDED.candidate_strengths,
				rejection_reasons = EXCLUDED.rejection_reasons,
				unknown_conditions = EXCLUDED.unknown_conditions,
				evidence = EXCLUDED.evidence,
				llm_extraction = EXCLUDED.llm_extraction,
				confidence = EXCLUDED.confidence,
				model_version = EXCLUDED.model_version,
				prompt_version = EXCLUDED.prompt_version,
				is_current = EXCLUDED.is_current,
				updated_at = now()
			RETURNING id, created_at, updated_at
		`,
			assessment.ID, assessment.JobID, assessment.CandidateID, assessment.AssessmentVersion, assessment.InputHash,
			assessment.EligibilityOutcome, reqChecksRaw, assessment.MatchScore, breakdownRaw, assessment.Priority,
			assessment.MatchedSkills, assessment.MissingSkills, assessment.CandidateStrengths,
			assessment.RejectionReasons, assessment.UnknownConditions,
			assessment.Evidence, assessment.LLMExtraction, assessment.Confidence,
			assessment.ModelVersion, assessment.PromptVersion, assessment.IsCurrent,
		).Scan(&assessment.ID, &assessment.CreatedAt, &assessment.UpdatedAt)
		return mapDBError(err)
	})
}

func scanAssessmentRow(scanner rowScanner) (*domain.JobAssessment, error) {
	var a domain.JobAssessment
	var reqChecksRaw, breakdownRaw, evidenceRaw, llmRaw []byte
	err := scanner.Scan(
		&a.ID, &a.JobID, &a.CandidateID, &a.AssessmentVersion, &a.InputHash,
		&a.EligibilityOutcome, &reqChecksRaw, &a.MatchScore, &breakdownRaw, &a.Priority,
		&a.MatchedSkills, &a.MissingSkills, &a.CandidateStrengths, &a.RejectionReasons, &a.UnknownConditions,
		&evidenceRaw, &llmRaw, &a.Confidence, &a.ModelVersion, &a.PromptVersion,
		&a.IsCurrent, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	a.RequirementChecks = []domain.RequirementCheck{}
	if len(reqChecksRaw) > 0 {
		if err := json.Unmarshal(reqChecksRaw, &a.RequirementChecks); err != nil {
			return nil, fmt.Errorf("unmarshal requirement_checks: %w", err)
		}
		if a.RequirementChecks == nil {
			a.RequirementChecks = []domain.RequirementCheck{}
		}
	}
	if len(breakdownRaw) > 0 {
		if err := json.Unmarshal(breakdownRaw, &a.ScoreBreakdown); err != nil {
			return nil, fmt.Errorf("unmarshal score_breakdown: %w", err)
		}
	}
	a.MatchedSkills = nonNilStrings(a.MatchedSkills)
	a.MissingSkills = nonNilStrings(a.MissingSkills)
	a.CandidateStrengths = nonNilStrings(a.CandidateStrengths)
	a.RejectionReasons = nonNilStrings(a.RejectionReasons)
	a.UnknownConditions = nonNilStrings(a.UnknownConditions)
	a.Evidence = defaultJSON(evidenceRaw, "[]")
	a.LLMExtraction = defaultJSON(llmRaw, "{}")
	return &a, nil
}
