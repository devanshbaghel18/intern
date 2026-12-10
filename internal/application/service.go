package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

const defaultBrowserTaskTTL = 30 * time.Minute

// Service implements the strict application state machine and policy-controlled
// submission authorization issuance. LLMs never interact with this service directly
// to issue submission authorizations.
type Service struct {
	store    domain.Store
	enqueuer domain.TaskEnqueuer
	taskTTL  time.Duration
	nowFn    func() time.Time
}

// NewService constructs an application Service.
func NewService(store domain.Store, enqueuer domain.TaskEnqueuer) *Service {
	return &Service{
		store:    store,
		enqueuer: enqueuer,
		taskTTL:  defaultBrowserTaskTTL,
		nowFn:    time.Now,
	}
}

// DraftAnswerInput represents a user edit to a single application answer.
type DraftAnswerInput struct {
	QuestionKey  string `json:"question_key"`
	QuestionText string `json:"question_text,omitempty"`
	AnswerText   string `json:"answer_text"`
	Approve      bool   `json:"approve"`
}

// UpdateDraftInput represents edits to cover letter and draft answers prior to approval.
type UpdateDraftInput struct {
	CoverLetter     *string            `json:"cover_letter,omitempty"`
	ResumeVersionID *uuid.UUID         `json:"resume_version_id,omitempty"`
	Answers         []DraftAnswerInput `json:"answers,omitempty"`
}

// ApproveInput configures optional approval overrides.
type ApproveInput struct {
	ExecutionMode      *domain.ExecutionMode `json:"execution_mode,omitempty"`
	IssueAuthorization bool                  `json:"issue_authorization,omitempty"`
	QueueBrowser       *bool                 `json:"queue_browser,omitempty"`
}

// ApproveResult reports the updated application and any created browser task.
type ApproveResult struct {
	Application         *domain.Application `json:"application"`
	BrowserTask         *domain.BrowserTask `json:"browser_task,omitempty"`
	AuthorizationIssued bool                `json:"authorization_issued"`
}

// ApplicationDetail aggregates application, job, resume, answers, and latest browser task.
type ApplicationDetail struct {
	Application       domain.Application         `json:"application"`
	Job               *domain.Job                `json:"job,omitempty"`
	Resume            *domain.ResumeVersion      `json:"resume,omitempty"`
	Answers           []domain.ApplicationAnswer `json:"answers"`
	LatestBrowserTask *domain.BrowserTask        `json:"latest_browser_task,omitempty"`
}

// GetDetail fetches the full application view for GET /api/v1/applications/{id}.
func (s *Service) GetDetail(ctx context.Context, appID, candidateID uuid.UUID) (*ApplicationDetail, error) {
	app, err := s.store.Applications().GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if app.CandidateID != candidateID {
		return nil, domain.ErrForbidden
	}

	detail := &ApplicationDetail{
		Application: *app,
		Answers:     []domain.ApplicationAnswer{},
	}

	if jobWithAssess, err := s.store.Jobs().GetJob(ctx, &candidateID, app.JobID); err == nil && jobWithAssess != nil {
		j := jobWithAssess.Job
		detail.Job = &j
	}
	if app.ResumeVersionID != nil {
		if res, err := s.store.Resumes().GetResume(ctx, *app.ResumeVersionID); err == nil {
			detail.Resume = res
		}
	}
	if answers, err := s.store.Applications().ListAnswers(ctx, app.ID); err == nil && answers != nil {
		detail.Answers = answers
	}
	if s.store.BrowserTasks() != nil {
		if bt, err := s.store.BrowserTasks().GetLatestForApplication(ctx, app.ID); err == nil {
			detail.LatestBrowserTask = bt
		}
	}
	return detail, nil
}

// UpdateDraft updates cover letter, resume selection, and answers before approval.
func (s *Service) UpdateDraft(ctx context.Context, appID, candidateID uuid.UUID, actorID, reqID, ip string, input UpdateDraftInput) (*domain.Application, error) {
	var updated *domain.Application
	now := s.nowFn().UTC()

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		app, err := tx.Applications().GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.CandidateID != candidateID {
			return domain.ErrForbidden
		}
		switch app.Status {
		case domain.AppStatusPrepared, domain.AppStatusAwaitingApproval, domain.AppStatusNeedsHumanIntervention, domain.AppStatusSubmissionFailed:
		default:
			return fmt.Errorf("%w: cannot edit draft in status %s", domain.ErrInvalidStateTransition, app.Status)
		}

		if input.CoverLetter != nil {
			app.CoverLetter = input.CoverLetter
		}
		if input.ResumeVersionID != nil {
			res, err := tx.Resumes().GetResume(ctx, *input.ResumeVersionID)
			if err != nil {
				return err
			}
			if res.CandidateID != candidateID || res.IsArchived {
				return fmt.Errorf("%w: invalid resume version", domain.ErrInvalidInput)
			}
			app.ResumeVersionID = input.ResumeVersionID
		}
		app.UpdatedAt = now
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}

		if len(input.Answers) > 0 {
			existingList, err := tx.Applications().ListAnswers(ctx, app.ID)
			if err != nil {
				return err
			}
			byKey := make(map[string]domain.ApplicationAnswer, len(existingList))
			for _, a := range existingList {
				byKey[a.QuestionKey] = a
			}

			for _, item := range input.Answers {
				key := strings.TrimSpace(item.QuestionKey)
				if key == "" {
					return fmt.Errorf("%w: answer question_key is required", domain.ErrInvalidInput)
				}
				ans, exists := byKey[key]
				if !exists {
					ans = domain.ApplicationAnswer{
						ID:            uuid.New(),
						ApplicationID: &app.ID,
						CandidateID:   candidateID,
						QuestionKey:   key,
						QuestionText:  item.QuestionText,
						Source:        "user",
						Confidence:    1.0,
						CreatedAt:     now,
					}
				}
				if item.QuestionText != "" {
					ans.QuestionText = item.QuestionText
				}
				val := item.AnswerText
				ans.AnswerText = &val
				ans.Source = "user"
				ans.UpdatedAt = now
				if item.Approve {
					ans.Classification = domain.ClassApproved
					ans.HumanApproved = true
					ans.ApprovedAt = &now
				} else if ans.Classification == "" || ans.Classification == domain.ClassUnknown {
					ans.Classification = domain.ClassDraft
				}
				if err := tx.Applications().UpsertAnswer(ctx, &ans); err != nil {
					return err
				}
			}
		}

		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.draft_updated",
			FromStatus:    strPtr(string(app.Status)),
			ToStatus:      strPtr(string(app.Status)),
			ActorType:     "user",
			ActorID:       strPtr(actorID),
			Message:       "Application draft updated",
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		recordAudit(ctx, tx, "user", actorID, "application.draft_updated", "application", app.ID.String(), reqID, ip, map[string]any{
			"answers_updated": len(input.Answers),
		}, now)

		updated = app
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// Approve transitions an application to APPROVED (and BROWSER_QUEUED when policy allows),
// issuing a policy-checked submission_authorization token for AUTO/approved-submit runs.
func (s *Service) Approve(ctx context.Context, appID, candidateID uuid.UUID, actorID, reqID, ip string, input ApproveInput) (*ApproveResult, error) {
	now := s.nowFn().UTC()
	var result ApproveResult
	var queuedTask *domain.BrowserTask

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		app, err := tx.Applications().GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.CandidateID != candidateID {
			return domain.ErrForbidden
		}
		if !domain.CanTransitionApplication(app.Status, domain.AppStatusApproved) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, domain.AppStatusApproved)
		}

		prefs, err := tx.Candidates().GetPreferences(ctx, candidateID)
		if err != nil {
			return err
		}
		stats, err := tx.Applications().GetApplicationStats(ctx, candidateID)
		if err != nil {
			return err
		}

		execMode := app.ExecutionMode
		if input.ExecutionMode != nil {
			execMode = *input.ExecutionMode
		} else if execMode == "" {
			execMode = prefs.ApplicationMode
		}

		shouldQueue := true
		if input.QueueBrowser != nil {
			shouldQueue = *input.QueueBrowser
		}

		if shouldQueue {
			if prefs.ApplicationsPaused {
				return fmt.Errorf("%w: applications are currently paused", domain.ErrPolicyBlocked)
			}
			if prefs.MaxDailyApplications <= 0 || stats.SubmittedToday >= prefs.MaxDailyApplications {
				return fmt.Errorf("%w: daily application limit (%d) reached", domain.ErrPolicyBlocked, prefs.MaxDailyApplications)
			}
		}

		prevStatus := app.Status
		app.Status = domain.AppStatusApproved
		app.ExecutionMode = execMode
		app.UpdatedAt = now
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.approved",
			FromStatus:    strPtr(string(prevStatus)),
			ToStatus:      strPtr(string(domain.AppStatusApproved)),
			ActorType:     "user",
			ActorID:       strPtr(actorID),
			Message:       "Application approved by user",
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		if shouldQueue {
			issueAuth := execMode == domain.ModeAuto || input.IssueAuthorization
			bt, authIssued, err := s.prepareAndQueueBrowserTaskTx(ctx, tx, app, candidateID, prefs, stats, execMode, "EXPLICIT_USER_APPROVAL", actorID, issueAuth, now)
			if err != nil {
				return err
			}
			queuedTask = bt
			result.BrowserTask = bt
			result.AuthorizationIssued = authIssued
		}

		recordAudit(ctx, tx, "user", actorID, "application.approved", "application", app.ID.String(), reqID, ip, map[string]any{
			"execution_mode":       execMode,
			"browser_queued":       queuedTask != nil,
			"authorization_issued": result.AuthorizationIssued,
		}, now)

		result.Application = app
		return nil
	})
	if err != nil {
		return nil, err
	}

	if queuedTask != nil && s.enqueuer != nil {
		if err := s.enqueuer.EnqueueBrowserExecution(ctx, queuedTask.ID, queuedTask.ApplicationID, queuedTask.IdempotencyKey); err != nil {
			return nil, fmt.Errorf("enqueue browser execution: %w", err)
		}
	}
	return &result, nil
}

// AuthorizeAuto deterministically evaluates AUTO_POLICY eligibility and issues a single-use
// submission_authorization token if and only if all deterministic policy gates pass.
func (s *Service) AuthorizeAuto(ctx context.Context, appID, candidateID uuid.UUID, reqID string) (*ApproveResult, error) {
	now := s.nowFn().UTC()
	var result ApproveResult
	var queuedTask *domain.BrowserTask

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		app, err := tx.Applications().GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.CandidateID != candidateID {
			return domain.ErrForbidden
		}
		if !domain.CanTransitionApplication(app.Status, domain.AppStatusApproved) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, domain.AppStatusApproved)
		}

		prefs, err := tx.Candidates().GetPreferences(ctx, candidateID)
		if err != nil {
			return err
		}
		if prefs.ApplicationMode != domain.ModeAuto {
			return fmt.Errorf("%w: execution mode is %s, not AUTO", domain.ErrPolicyBlocked, prefs.ApplicationMode)
		}
		if prefs.ApplicationsPaused {
			return fmt.Errorf("%w: applications are paused", domain.ErrPolicyBlocked)
		}

		stats, err := tx.Applications().GetApplicationStats(ctx, candidateID)
		if err != nil {
			return err
		}
		if prefs.MaxDailyApplications <= 0 || stats.SubmittedToday >= prefs.MaxDailyApplications {
			return fmt.Errorf("%w: daily application limit (%d) reached", domain.ErrPolicyBlocked, prefs.MaxDailyApplications)
		}

		assessment, err := tx.Assessments().GetCurrentAssessment(ctx, app.JobID, candidateID)
		if err != nil {
			return fmt.Errorf("%w: current assessment required for AUTO authorization", domain.ErrPolicyBlocked)
		}
		if assessment.EligibilityOutcome != domain.EligibilityPass {
			return fmt.Errorf("%w: eligibility outcome is %s (must be PASS)", domain.ErrPolicyBlocked, assessment.EligibilityOutcome)
		}
		if assessment.MatchScore < prefs.MinRelevanceScore {
			return fmt.Errorf("%w: match score %d below minimum %d", domain.ErrPolicyBlocked, assessment.MatchScore, prefs.MinRelevanceScore)
		}

		answers, err := tx.Applications().ListAnswers(ctx, app.ID)
		if err != nil {
			return err
		}
		for _, ans := range answers {
			if !ans.Classification.CanAutoProceed() {
				return fmt.Errorf("%w: answer %q has classification %s", domain.ErrPolicyBlocked, ans.QuestionKey, ans.Classification)
			}
		}

		prevStatus := app.Status
		app.Status = domain.AppStatusApproved
		app.ExecutionMode = domain.ModeAuto
		app.UpdatedAt = now
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.auto_approved",
			FromStatus:    strPtr(string(prevStatus)),
			ToStatus:      strPtr(string(domain.AppStatusApproved)),
			ActorType:     "system",
			ActorID:       strPtr("auto_policy"),
			Message:       "Application approved by deterministic AUTO policy",
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		bt, authIssued, err := s.prepareAndQueueBrowserTaskTx(ctx, tx, app, candidateID, prefs, stats, domain.ModeAuto, "AUTO_POLICY", "auto_policy", true, now)
		if err != nil {
			return err
		}
		queuedTask = bt
		result.BrowserTask = bt
		result.AuthorizationIssued = authIssued
		result.Application = app

		recordAudit(ctx, tx, "system", "auto_policy", "application.auto_authorized", "application", app.ID.String(), reqID, "", map[string]any{
			"match_score":   assessment.MatchScore,
			"submitted_day": stats.SubmittedToday,
		}, now)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if queuedTask != nil && s.enqueuer != nil {
		if err := s.enqueuer.EnqueueBrowserExecution(ctx, queuedTask.ID, queuedTask.ApplicationID, queuedTask.IdempotencyKey); err != nil {
			return nil, fmt.Errorf("enqueue browser execution: %w", err)
		}
	}
	return &result, nil
}

func (s *Service) prepareAndQueueBrowserTaskTx(
	ctx context.Context,
	tx domain.Store,
	app *domain.Application,
	candidateID uuid.UUID,
	prefs *domain.Preferences,
	stats *domain.ApplicationStats,
	execMode domain.ExecutionMode,
	authType string,
	authorizedBy string,
	issueAuth bool,
	now time.Time,
) (*domain.BrowserTask, bool, error) {
	profile, err := tx.Candidates().GetPrimaryProfile(ctx)
	if err != nil {
		return nil, false, err
	}
	jobWithAssess, err := tx.Jobs().GetJob(ctx, &candidateID, app.JobID)
	if err != nil {
		return nil, false, err
	}
	job := jobWithAssess.Job

	answers, err := tx.Applications().ListAnswers(ctx, app.ID)
	if err != nil {
		return nil, false, err
	}
	if issueAuth {
		for _, ans := range answers {
			if !ans.Classification.CanAutoProceed() {
				return nil, false, fmt.Errorf("%w: answer %q has classification %s and cannot be auto-submitted", domain.ErrPolicyBlocked, ans.QuestionKey, ans.Classification)
			}
		}
	}

	var resume *domain.ResumeVersion
	if app.ResumeVersionID != nil {
		r, err := tx.Resumes().GetResume(ctx, *app.ResumeVersionID)
		if err == nil && r != nil && !r.IsArchived {
			resume = r
		}
	}
	if resume == nil {
		resumes, err := tx.Resumes().ListResumes(ctx, candidateID)
		if err == nil {
			for i := range resumes {
				if !resumes[i].IsArchived && resumes[i].IsDefault {
					resume = &resumes[i]
					break
				}
			}
			if resume == nil && len(resumes) > 0 && !resumes[0].IsArchived {
				resume = &resumes[0]
			}
		}
	}
	if resume == nil && execMode != domain.ModeMonitor {
		return nil, false, fmt.Errorf("%w: an uploaded resume is required before queuing browser execution", domain.ErrPolicyBlocked)
	}

	if !domain.CanTransitionApplication(app.Status, domain.AppStatusBrowserQueued) {
		return nil, false, fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, domain.AppStatusBrowserQueued)
	}

	taskID := uuid.New()
	expiresAt := now.Add(s.taskTTL)

	var subAuth *domain.BrowserSubmissionAuth
	authIssued := false
	if issueAuth {
		rawToken, tokenHash, err := auth.GenerateSessionToken()
		if err != nil {
			return nil, false, err
		}
		authzID := uuid.New()
		policySnapshot, _ := json.Marshal(map[string]any{
			"execution_mode":         execMode,
			"submitted_today":        stats.SubmittedToday,
			"max_daily_applications": prefs.MaxDailyApplications,
			"applications_paused":    prefs.ApplicationsPaused,
			"min_relevance_score":    prefs.MinRelevanceScore,
		})
		authzRecord := &domain.SubmissionAuthorization{
			ID:                authzID,
			ApplicationID:     app.ID,
			BrowserTaskID:     &taskID,
			AuthorizedBy:      authorizedBy,
			AuthorizationType: authType,
			TokenHash:         tokenHash,
			ExpiresAt:         expiresAt,
			PolicySnapshot:    policySnapshot,
			CreatedAt:         now,
		}
		if err := tx.Applications().CreateSubmissionAuthorization(ctx, authzRecord); err != nil {
			return nil, false, err
		}
		subAuth = &domain.BrowserSubmissionAuth{
			AuthorizationID: authzID,
			Token:           rawToken,
			ExpiresAt:       expiresAt,
		}
		authIssued = true
	}

	expectedDomain := extractHost(job.ApplicationURL)
	allowedDomains := buildAllowedDomains(expectedDomain)
	approvedAnswers := make([]domain.BrowserApprovedAnswer, 0, len(answers))
	for _, a := range answers {
		if a.AnswerText == nil {
			continue
		}
		if a.Classification.CanAutoProceed() || execMode == domain.ModeAssisted {
			approvedAnswers = append(approvedAnswers, domain.BrowserApprovedAnswer{
				QuestionKey:    a.QuestionKey,
				QuestionText:   a.QuestionText,
				AnswerText:     *a.AnswerText,
				Classification: a.Classification,
			})
		}
	}

	candidateFields := buildCandidateFields(profile)
	var resumeRef domain.BrowserResumeRef
	if resume != nil {
		resumeRef = domain.BrowserResumeRef{
			ResumeVersionID: resume.ID,
			FileName:        resume.FileName,
			FilePath:        resume.StoragePath,
			SHA256Hash:      resume.SHA256Hash,
		}
	}

	idempKey := fmt.Sprintf("app-%s-task-%s", app.ID.String(), taskID.String()[:8])
	taskReq := domain.BrowserTaskRequest{
		TaskID:                  taskID,
		ApplicationID:           app.ID,
		IdempotencyKey:          idempKey,
		ExpectedCompany:         job.CompanyName,
		Position:                job.Title,
		OfficialApplicationURL:  job.ApplicationURL,
		AllowedDomains:          allowedDomains,
		ExecutionMode:           execMode,
		ExpiresAt:               expiresAt,
		CandidateFields:         candidateFields,
		ApprovedAnswers:         approvedAnswers,
		Resume:                  resumeRef,
		SubmissionAuthorization: subAuth,
	}
	payloadBytes, err := json.Marshal(taskReq)
	if err != nil {
		return nil, false, err
	}

	bt := &domain.BrowserTask{
		ID:              taskID,
		ApplicationID:   app.ID,
		IdempotencyKey:  idempKey,
		ExecutionMode:   execMode,
		TargetURL:       job.ApplicationURL,
		ExpectedDomain:  expectedDomain,
		Status:          domain.BrowserTaskPending,
		Payload:         payloadBytes,
		Result:          json.RawMessage(`{}`),
		ScreenshotPaths: []string{},
		ExpiresAt:       expiresAt,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := tx.BrowserTasks().CreateTask(ctx, bt); err != nil {
		return nil, false, err
	}

	app.Status = domain.AppStatusBrowserQueued
	app.UpdatedAt = now
	if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
		return nil, false, err
	}

	if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
		ID:            uuid.New(),
		ApplicationID: app.ID,
		EventType:     "application.browser_queued",
		FromStatus:    strPtr(string(domain.AppStatusApproved)),
		ToStatus:      strPtr(string(domain.AppStatusBrowserQueued)),
		ActorType:     "system",
		ActorID:       strPtr(authorizedBy),
		Message:       fmt.Sprintf("Queued %s browser task", execMode),
		Metadata:      json.RawMessage(`{}`),
		CreatedAt:     now,
	}); err != nil {
		return nil, false, err
	}

	return bt, authIssued, nil
}

// Reject transitions an application to REJECTED.
func (s *Service) Reject(ctx context.Context, appID, candidateID uuid.UUID, actorID, reason, reqID, ip string) (*domain.Application, error) {
	now := s.nowFn().UTC()
	var updated *domain.Application

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		app, err := tx.Applications().GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.CandidateID != candidateID {
			return domain.ErrForbidden
		}
		if !domain.CanTransitionApplication(app.Status, domain.AppStatusRejected) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, domain.AppStatusRejected)
		}

		prev := app.Status
		app.Status = domain.AppStatusRejected
		app.UpdatedAt = now
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}

		msg := "Application rejected by user"
		if strings.TrimSpace(reason) != "" {
			msg = "Application rejected: " + strings.TrimSpace(reason)
		}
		meta, _ := json.Marshal(map[string]string{"reason": strings.TrimSpace(reason)})
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.rejected",
			FromStatus:    strPtr(string(prev)),
			ToStatus:      strPtr(string(domain.AppStatusRejected)),
			ActorType:     "user",
			ActorID:       strPtr(actorID),
			Message:       msg,
			Metadata:      meta,
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		recordAudit(ctx, tx, "user", actorID, "application.rejected", "application", app.ID.String(), reqID, ip, map[string]any{
			"reason": strings.TrimSpace(reason),
		}, now)
		updated = app
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// UpdateOutcomeStatus handles manual lifecycle transitions (INTERVIEW, OFFER, OUTCOME_REJECTED, WITHDRAWN, or confirming SUBMITTED).
func (s *Service) UpdateOutcomeStatus(ctx context.Context, appID, candidateID uuid.UUID, target domain.ApplicationStatus, actorID, message, confirmationRef, reqID, ip string) (*domain.Application, error) {
	now := s.nowFn().UTC()
	var updated *domain.Application

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		app, err := tx.Applications().GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.CandidateID != candidateID {
			return domain.ErrForbidden
		}
		if !domain.CanTransitionApplication(app.Status, target) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, target)
		}

		prev := app.Status
		app.Status = target
		app.UpdatedAt = now
		if target == domain.AppStatusSubmitted && app.SubmittedAt == nil {
			app.SubmittedAt = &now
		}
		if strings.TrimSpace(confirmationRef) != "" {
			ref := strings.TrimSpace(confirmationRef)
			app.ConfirmationRef = &ref
		}
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}

		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = fmt.Sprintf("Application status updated to %s", target)
		}
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.status_updated",
			FromStatus:    strPtr(string(prev)),
			ToStatus:      strPtr(string(target)),
			ActorType:     "user",
			ActorID:       strPtr(actorID),
			Message:       msg,
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		recordAudit(ctx, tx, "user", actorID, "application.status_updated", "application", app.ID.String(), reqID, ip, map[string]any{
			"from_status": prev,
			"to_status":   target,
		}, now)
		updated = app
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// MarkBrowserRunning transitions a BROWSER_QUEUED application to BROWSER_RUNNING and updates BrowserTask.
func (s *Service) MarkBrowserRunning(ctx context.Context, taskID uuid.UUID) (*domain.BrowserTask, error) {
	now := s.nowFn().UTC()
	var task *domain.BrowserTask

	err := s.store.WithTx(ctx, func(tx domain.Store) error {
		bt, err := tx.BrowserTasks().GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		app, err := tx.Applications().GetApplication(ctx, bt.ApplicationID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionApplication(app.Status, domain.AppStatusBrowserRunning) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, domain.AppStatusBrowserRunning)
		}

		bt.Status = domain.BrowserTaskRunning
		bt.StartedAt = &now
		bt.UpdatedAt = now
		if err := tx.BrowserTasks().UpdateTaskResult(ctx, bt); err != nil {
			return err
		}

		prev := app.Status
		app.Status = domain.AppStatusBrowserRunning
		app.UpdatedAt = now
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}

		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.browser_running",
			FromStatus:    strPtr(string(prev)),
			ToStatus:      strPtr(string(domain.AppStatusBrowserRunning)),
			ActorType:     "browser_worker",
			ActorID:       strPtr(bt.ID.String()),
			Message:       "Browser worker started execution",
			Metadata:      json.RawMessage(`{}`),
			CreatedAt:     now,
		}); err != nil {
			return err
		}
		task = bt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// HandleBrowserResult processes the BrowserTaskResult returned by browser-worker and applies strict state transitions.
func (s *Service) HandleBrowserResult(ctx context.Context, taskID uuid.UUID, res *domain.BrowserTaskResult) error {
	if res == nil {
		return errors.New("browser task result is nil")
	}
	now := s.nowFn().UTC()

	return s.store.WithTx(ctx, func(tx domain.Store) error {
		bt, err := tx.BrowserTasks().GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		app, err := tx.Applications().GetApplication(ctx, bt.ApplicationID)
		if err != nil {
			return err
		}

		resBytes, err := json.Marshal(res)
		if err != nil {
			return err
		}
		bt.Status = res.Status
		bt.InterventionReason = res.InterventionReason
		bt.Result = resBytes
		if res.ScreenshotPaths != nil {
			bt.ScreenshotPaths = res.ScreenshotPaths
		}
		bt.CompletedAt = &now
		bt.UpdatedAt = now
		if err := tx.BrowserTasks().UpdateTaskResult(ctx, bt); err != nil {
			return err
		}

		var nextStatus domain.ApplicationStatus
		switch res.Status {
		case domain.BrowserTaskPausedAssisted:
			nextStatus = domain.AppStatusAwaitingApproval
		case domain.BrowserTaskCompleted:
			if res.Submitted {
				nextStatus = domain.AppStatusSubmitted
			} else {
				nextStatus = domain.AppStatusAwaitingApproval
			}
		case domain.BrowserTaskNeedsIntervention:
			nextStatus = domain.AppStatusNeedsHumanIntervention
		case domain.BrowserTaskFailed, domain.BrowserTaskExpired, domain.BrowserTaskCancelled:
			nextStatus = domain.AppStatusSubmissionFailed
		default:
			nextStatus = domain.AppStatusNeedsHumanIntervention
		}

		if !domain.CanTransitionApplication(app.Status, nextStatus) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, app.Status, nextStatus)
		}

		prev := app.Status
		app.Status = nextStatus
		app.UpdatedAt = now
		if len(res.UnknownFields) > 0 {
			app.UnknownFields = res.UnknownFields
		}
		if nextStatus == domain.AppStatusSubmitted {
			app.SubmittedAt = &now
			app.ConfirmationRef = res.ConfirmationRef
			if len(res.ConfirmationEvidence) > 0 {
				app.ConfirmationEvidence = res.ConfirmationEvidence
			}
			// Mark submission authorization as used if present in the task request payload
			var reqPayload domain.BrowserTaskRequest
			if err := json.Unmarshal(bt.Payload, &reqPayload); err == nil && reqPayload.SubmissionAuthorization != nil {
				_ = tx.Applications().MarkAuthorizationUsed(ctx, reqPayload.SubmissionAuthorization.AuthorizationID)
			}
		}
		if res.InterventionReason != nil && *res.InterventionReason != "" {
			app.Warnings = append(app.Warnings, *res.InterventionReason)
		}
		if err := tx.Applications().UpdateApplication(ctx, app); err != nil {
			return err
		}

		msg := fmt.Sprintf("Browser task finished with status %s", res.Status)
		if res.InterventionReason != nil {
			msg = fmt.Sprintf("Browser task paused for human intervention: %s", *res.InterventionReason)
		}
		if err := tx.Applications().AppendEvent(ctx, &domain.ApplicationEvent{
			ID:            uuid.New(),
			ApplicationID: app.ID,
			EventType:     "application.browser_result",
			FromStatus:    strPtr(string(prev)),
			ToStatus:      strPtr(string(nextStatus)),
			ActorType:     "browser_worker",
			ActorID:       strPtr(bt.ID.String()),
			Message:       msg,
			Metadata:      resBytes,
			CreatedAt:     now,
		}); err != nil {
			return err
		}

		recordAudit(ctx, tx, "browser_worker", bt.ID.String(), "application.browser_result", "application", app.ID.String(), "", "", map[string]any{
			"browser_status": res.Status,
			"submitted":      res.Submitted,
			"to_status":      nextStatus,
		}, now)
		return nil
	})
}

func buildCandidateFields(p *domain.CandidateProfile) map[string]string {
	fields := map[string]string{
		"full_name":       p.FullName,
		"email":           p.Email,
		"location":        p.Location,
		"university":      p.University,
		"degree":          p.Degree,
		"major":           p.Major,
		"graduation_year": strconv.Itoa(p.ExpectedGraduationYear),
	}
	if p.Phone != nil {
		fields["phone"] = *p.Phone
	}
	if p.LinkedInURL != nil {
		fields["linkedin_url"] = *p.LinkedInURL
	}
	if p.GitHubURL != nil {
		fields["github_url"] = *p.GitHubURL
	}
	if p.PortfolioURL != nil {
		fields["portfolio_url"] = *p.PortfolioURL
	}
	return fields
}

func extractHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func buildAllowedDomains(expected string) []string {
	seen := map[string]bool{}
	var domains []string
	add := func(d string) {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" && !seen[d] {
			seen[d] = true
			domains = append(domains, d)
		}
	}
	add(expected)
	for _, ats := range []string{"boards.greenhouse.io", "job-boards.greenhouse.io", "jobs.lever.co", "jobs.ashbyhq.com"} {
		if expected == ats || strings.HasSuffix(expected, "."+ats) {
			add(ats)
		}
	}
	return domains
}

func recordAudit(ctx context.Context, s domain.Store, actorType, actorID, action, resourceType, resourceID, reqID, ip string, details map[string]any, now time.Time) {
	if s.Audit() == nil {
		return
	}
	b, _ := json.Marshal(details)
	var rid *string
	if resourceID != "" {
		rid = &resourceID
	}
	var rq *string
	if reqID != "" {
		rq = &reqID
	}
	var ipa *string
	if ip != "" {
		ipa = &ip
	}
	_ = s.Audit().Record(ctx, &domain.AuditLog{
		ID:           uuid.New(),
		ActorType:    actorType,
		ActorID:      actorID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   rid,
		RequestID:    rq,
		IPAddress:    ipa,
		Details:      b,
		CreatedAt:    now,
	})
}

func strPtr(s string) *string { return &s }
