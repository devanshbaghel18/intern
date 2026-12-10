package preparation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/preparation/answers"
	"github.com/devansh/internpilot/internal/preparation/candidate"
	"github.com/devansh/internpilot/internal/preparation/generation"
	"github.com/devansh/internpilot/internal/preparation/resume"
	"github.com/google/uuid"
)

// PreparedResult bundles the created or updated Application, selected Resume, and Answers.
type PreparedResult struct {
	Application    *domain.Application        `json:"application"`
	SelectedResume *domain.ResumeVersion      `json:"selected_resume,omitempty"`
	Answers        []domain.ApplicationAnswer `json:"answers"`
	Tailoring      generation.TailoringOutput `json:"tailoring"`
}

// Service orchestrates application preparation: resume selection, fact grounding,
// answer bank resolution, question classification, cover letter & tailoring generation.
type Service struct {
	store domain.Store
	gen   *generation.Generator
	nowFn func() time.Time
}

// NewService constructs a top-level preparation Service.
func NewService(store domain.Store, llm domain.LLMClient) *Service {
	return &Service{
		store: store,
		gen:   generation.NewGenerator(llm),
		nowFn: time.Now,
	}
}

// DefaultStandardQuestions returns baseline application questions prepared when no
// ATS form schema has been captured yet.
func DefaultStandardQuestions(job domain.Job) []answers.QuestionInput {
	return []answers.QuestionInput{
		{Key: "full_name", Text: "Full Name", Required: true},
		{Key: "email", Text: "Email Address", Required: true},
		{Key: "university", Text: "University / College", Required: true},
		{Key: "graduation_year", Text: "Expected Graduation Year", Required: true},
		{Key: "why_company", Text: fmt.Sprintf("Why are you interested in %s?", job.CompanyName), Required: false},
	}
}

// PrepareApplication implements tasks.PreparationRunner.
func (s *Service) PrepareApplication(ctx context.Context, jobID, candidateID uuid.UUID, regenerate bool) error {
	_, err := s.PrepareApplicationWithQuestions(ctx, jobID, candidateID, nil, regenerate)
	return err
}

// PrepareApplicationWithQuestions prepares or regenerates an application package
// grounded strictly in verified candidate facts and uploaded resumes.
func (s *Service) PrepareApplicationWithQuestions(
	ctx context.Context,
	jobID, candidateID uuid.UUID,
	questions []answers.QuestionInput,
	regenerate bool,
) (*PreparedResult, error) {
	now := s.nowFn().UTC()

	profile, err := s.store.Candidates().GetPrimaryProfile(ctx)
	if err != nil {
		return nil, err
	}
	if profile.ID != candidateID {
		return nil, domain.ErrForbidden
	}

	prefs, err := s.store.Candidates().GetPreferences(ctx, candidateID)
	if err != nil {
		return nil, err
	}

	jobWithAssess, err := s.store.Jobs().GetJob(ctx, &candidateID, jobID)
	if err != nil {
		return nil, err
	}
	job := jobWithAssess.Job

	existingApp, existingErr := s.store.Applications().GetApplicationByJobCandidate(ctx, jobID, candidateID)
	if existingErr == nil && existingApp != nil && !regenerate {
		existingAnswers, _ := s.store.Applications().ListAnswers(ctx, existingApp.ID)
		return &PreparedResult{
			Application: existingApp,
			Answers:     existingAnswers,
		}, nil
	}
	if existingErr != nil && !errors.Is(existingErr, domain.ErrNotFound) {
		return nil, existingErr
	}

	allFacts, err := s.store.Candidates().ListFacts(ctx, candidateID, nil, nil)
	if err != nil {
		return nil, err
	}
	grounding := candidate.BuildGroundingBundle(profile, allFacts)

	resumes, err := s.store.Resumes().ListResumes(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	sel := resume.SelectBestResume(resumes, job)

	bankAnswers, err := s.store.Applications().ListBankAnswers(ctx, candidateID)
	if err != nil {
		return nil, err
	}

	tailoring, err := s.gen.GenerateTailoring(ctx, job, grounding, sel.Resume)
	if err != nil {
		return nil, err
	}
	cover, err := s.gen.GenerateCoverLetter(ctx, job, grounding, sel.Resume)
	if err != nil {
		return nil, err
	}

	if len(questions) == 0 {
		questions = DefaultStandardQuestions(job)
	}

	type unknownFieldNote struct {
		QuestionKey  string                        `json:"question_key"`
		QuestionText string                        `json:"question_text"`
		Reason       string                        `json:"reason"`
		Class        domain.QuestionClassification `json:"classification"`
	}

	var resolvedAnswers []domain.ApplicationAnswer
	var warnings []string
	var unknownFields []unknownFieldNote
	needsHumanReview := false

	for _, q := range questions {
		ans, reason := answers.ResolveQuestion(candidateID, q, grounding, bankAnswers, now)
		if ans.Classification == domain.ClassDraft && ans.AnswerText == nil {
			ans = s.gen.DraftAnswer(ctx, job, grounding, q, ans)
		}
		if !ans.Classification.CanAutoProceed() {
			needsHumanReview = true
			if ans.Classification != domain.ClassDraft {
				warnings = append(warnings, fmt.Sprintf("%s (%s): %s", ans.QuestionKey, ans.Classification, reason))
				unknownFields = append(unknownFields, unknownFieldNote{
					QuestionKey:  ans.QuestionKey,
					QuestionText: ans.QuestionText,
					Reason:       reason,
					Class:        ans.Classification,
				})
			}
		}
		resolvedAnswers = append(resolvedAnswers, ans)
	}

	if sel.Resume == nil {
		needsHumanReview = true
		warnings = append(warnings, "no active resume uploaded")
	}

	tailoringPayload, _ := json.Marshal(map[string]any{
		"selection_reason":     sel.Reason,
		"target_category":      sel.TargetCategory,
		"emphasized_skills":    tailoring.EmphasizedSkills,
		"highlighted_projects": tailoring.HighlightedProjects,
		"supporting_fact_ids":  tailoring.SupportingFactIDs,
		"uncertainties":        append(tailoring.Uncertainties, cover.Uncertainties...),
		"cover_letter_meta": map[string]any{
			"supporting_fact_ids": cover.SupportingFactIDs,
			"model_version":       cover.ModelVersion,
			"prompt_version":      cover.PromptVersion,
			"confidence":          cover.Confidence,
		},
	})
	unknownBytes, _ := json.Marshal(unknownFields)
	if warnings == nil {
		warnings = []string{}
	}

	targetStatus := domain.AppStatusPrepared
	if needsHumanReview {
		targetStatus = domain.AppStatusAwaitingApproval
	}

	var savedApp *domain.Application
	err = s.store.WithTx(ctx, func(tx domain.Store) error {
		var app *domain.Application
		isCreate := existingApp == nil
		if isCreate {
			var assessID *uuid.UUID
			if jobWithAssess.Assessment != nil {
				id := jobWithAssess.Assessment.ID
				assessID = &id
			}
			var resumeID *uuid.UUID
			if sel.Resume != nil {
				id := sel.Resume.ID
				resumeID = &id
			}
			app = &domain.Application{
				ID:                   uuid.New(),
				JobID:                jobID,
				CandidateID:          candidateID,
				AssessmentID:         assessID,
				ResumeVersionID:      resumeID,
				Status:               targetStatus,
				ExecutionMode:        prefs.ApplicationMode,
				CoverLetter:          &cover.CoverLetter,
				TailoringNotes:       tailoringPayload,
				Warnings:             warnings,
				UnknownFields:        unknownBytes,
				ConfirmationEvidence: json.RawMessage(`{}`),
				CreatedAt:            now,
				UpdatedAt:            now,
			}
			if err := tx.Applications().CreateApplication(ctx, app); err != nil {
				return err
			}
		} else {
			app = existingApp
			switch app.Status {
			case domain.AppStatusPrepared, domain.AppStatusAwaitingApproval, domain.AppStatusNeedsHumanIntervention, domain.AppStatusSubmissionFailed:
			default:
				return fmt.Errorf("%w: cannot regenerate application in status %s", domain.ErrInvalidStateTransition, app.Status)
			}
			if sel.Resume != nil {
				id := sel.Resume.ID
				app.ResumeVersionID = &id
			}
			app.Status = targetStatus
			app.CoverLetter = &cover.CoverLetter
			app.TailoringNotes = tailoringPayload
			app.Warnings = warnings
			app.UnknownFields = unknownBytes
			app.UpdatedAt = now
			if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
				return err
			}
		}

		for i := range resolvedAnswers {
			appIDCopy := app.ID
			resolvedAnswers[i].ApplicationID = &appIDCopy
			if err := tx.Applications().UpsertAnswer(ctx, &resolvedAnswers[i]); err != nil {
				return err
			}
		}

		evType := "application.prepared"
		evMsg := "Prepared application package"
		if !isCreate {
			evType = "application.regenerated"
			evMsg = "Regenerated application draft package"
		}
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     evType,
			ToStatus:      strPtr(string(app.Status)),
			ActorType:     "system",
			ActorID:       strPtr("preparation"),
			Message:       evMsg,
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		if tx.Audit() != nil {
			details, _ := json.Marshal(map[string]any{
				"job_id":       jobID.String(),
				"status":       app.Status,
				"answer_count": len(resolvedAnswers),
				"warnings":     len(warnings),
			})
			rid := app.ID.String()
			_ = tx.Audit().Record(ctx, &domain.AuditLog{
				ID:           uuid.New(),
				ActorType:    "system",
				ActorID:      "preparation",
				Action:       evType,
				ResourceType: "application",
				ResourceID:   &rid,
				Details:      details,
				CreatedAt:    now,
			})
		}

		savedApp = app
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &PreparedResult{
		Application:    savedApp,
		SelectedResume: sel.Resume,
		Answers:        resolvedAnswers,
		Tailoring:      tailoring,
	}, nil
}

func strPtr(s string) *string { return &s }
