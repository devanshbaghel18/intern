package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/preparation/resume"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// DiscoveryRunner abstracts Wave-2 discovery execution.
type DiscoveryRunner interface {
	ScanAll(ctx context.Context, triggeredBy, requestID string) error
	ScanCompany(ctx context.Context, companyID uuid.UUID, force bool, requestID string) error
	VerifyJobFreshness(ctx context.Context, jobID uuid.UUID) error
}

// AssessmentRunner abstracts Wave-2 eligibility/scoring evaluation.
type AssessmentRunner interface {
	AssessJob(ctx context.Context, jobID, candidateID uuid.UUID, force bool) error
}

// PreparationRunner abstracts Wave-2 application preparation/regeneration.
type PreparationRunner interface {
	PrepareApplication(ctx context.Context, jobID, candidateID uuid.UUID, regenerate bool) error
}

// NotificationSender abstracts optional notification delivery.
type NotificationSender interface {
	Send(ctx context.Context, applicationID uuid.UUID, eventType, message string) error
}

// WorkerDeps wires dependencies required by background task handlers.
type WorkerDeps struct {
	Logger          *slog.Logger
	Store           domain.Store
	Enqueuer        domain.TaskEnqueuer
	AppService      *application.Service
	BrowserExecutor domain.BrowserExecutor
	Discovery       DiscoveryRunner
	Assessment      AssessmentRunner
	Preparation     PreparationRunner
	Notifier        NotificationSender
	ObjectStorage   domain.ObjectStorage
	LLMClient       domain.LLMClient
}

// NewWorkerMux registers all InternPilot Asynq handlers.
func NewWorkerMux(deps WorkerDeps) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TypeDiscoveryScanAll, handleScanAll(deps))
	mux.HandleFunc(TypeDiscoveryScanCompany, handleScanCompany(deps))
	mux.HandleFunc(TypeJobVerifyFreshness, handleVerifyFreshness(deps))
	mux.HandleFunc(TypeJobAssess, handleAssessJob(deps))
	mux.HandleFunc(TypeApplicationPrepare, handlePrepareApplication(deps))
	mux.HandleFunc(TypeApplicationBrowserExec, handleBrowserExec(deps))
	mux.HandleFunc(TypeApplicationVerify, handleApplicationVerify(deps))
	mux.HandleFunc(TypeNotificationSend, handleNotificationSend(deps))
	mux.HandleFunc(TypeResumeExtract, handleResumeExtract(deps))
	return mux
}

func handleResumeExtract(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p ResumeExtractPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		tenantID, err := uuid.Parse(p.TenantID)
		if err != nil {
			return fmt.Errorf("%w: invalid tenant_id", asynq.SkipRetry)
		}
		candID, err := uuid.Parse(p.CandidateID)
		if err != nil {
			return fmt.Errorf("%w: invalid candidate_id", asynq.SkipRetry)
		}
		docID, err := uuid.Parse(p.ResumeDocumentID)
		if err != nil {
			return fmt.Errorf("%w: invalid resume_document_id", asynq.SkipRetry)
		}
		if deps.Store == nil || deps.ObjectStorage == nil {
			return nil
		}
		return resume.ExtractAndPersistOnboarding(ctx, deps.Store, deps.ObjectStorage, deps.LLMClient, tenantID, candID, docID)
	}
}

func handleScanAll(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p ScanAllPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		if deps.Discovery != nil {
			return deps.Discovery.ScanAll(ctx, p.TriggeredBy, p.RequestID)
		}
		if deps.Store == nil || deps.Enqueuer == nil {
			return nil
		}
		companies, err := deps.Store.Companies().ListEnabledDueForScan(ctx)
		if err != nil {
			return err
		}
		for _, c := range companies {
			if err := deps.Enqueuer.EnqueueScanCompany(ctx, c.ID, false, p.RequestID); err != nil && deps.Logger != nil {
				deps.Logger.Warn("failed to enqueue company scan", "company_id", c.ID.String(), "error", err)
			}
		}
		return nil
	}
}

func handleScanCompany(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p ScanCompanyPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		companyID, err := uuid.Parse(p.CompanyID)
		if err != nil {
			return fmt.Errorf("%w: invalid company_id", asynq.SkipRetry)
		}
		if deps.Discovery != nil {
			return deps.Discovery.ScanCompany(ctx, companyID, p.Force, p.RequestID)
		}
		if deps.Logger != nil {
			deps.Logger.Info("discovery runner not configured; skipping company scan", "company_id", companyID.String())
		}
		return nil
	}
}

func handleVerifyFreshness(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p VerifyFreshnessPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		jobID, err := uuid.Parse(p.JobID)
		if err != nil {
			return fmt.Errorf("%w: invalid job_id", asynq.SkipRetry)
		}
		if deps.Discovery != nil {
			return deps.Discovery.VerifyJobFreshness(ctx, jobID)
		}
		return nil
	}
}

func handleAssessJob(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p AssessJobPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		jobID, err := uuid.Parse(p.JobID)
		if err != nil {
			return fmt.Errorf("%w: invalid job_id", asynq.SkipRetry)
		}
		candID, err := uuid.Parse(p.CandidateID)
		if err != nil {
			return fmt.Errorf("%w: invalid candidate_id", asynq.SkipRetry)
		}
		if deps.Assessment != nil {
			return deps.Assessment.AssessJob(ctx, jobID, candID, p.Force)
		}
		return nil
	}
}

func handlePrepareApplication(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p PrepareApplicationPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		jobID, err := uuid.Parse(p.JobID)
		if err != nil {
			return fmt.Errorf("%w: invalid job_id", asynq.SkipRetry)
		}
		candID, err := uuid.Parse(p.CandidateID)
		if err != nil {
			return fmt.Errorf("%w: invalid candidate_id", asynq.SkipRetry)
		}
		if deps.Preparation != nil {
			return deps.Preparation.PrepareApplication(ctx, jobID, candID, p.Regenerate)
		}
		return nil
	}
}

func handleBrowserExec(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p BrowserExecPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		taskID, err := uuid.Parse(p.BrowserTaskID)
		if err != nil {
			return fmt.Errorf("%w: invalid browser_task_id", asynq.SkipRetry)
		}
		appID, err := uuid.Parse(p.ApplicationID)
		if err != nil {
			return fmt.Errorf("%w: invalid application_id", asynq.SkipRetry)
		}

		if deps.Store == nil || deps.AppService == nil || deps.BrowserExecutor == nil {
			return fmt.Errorf("%w: browser execution dependencies not wired", asynq.SkipRetry)
		}

		bt, err := deps.Store.BrowserTasks().GetTask(ctx, taskID)
		if err != nil {
			return fmt.Errorf("%w: load browser task: %v", asynq.SkipRetry, err)
		}

		var req domain.BrowserTaskRequest
		if err := json.Unmarshal(bt.Payload, &req); err != nil {
			return fmt.Errorf("%w: decode browser task payload: %v", asynq.SkipRetry, err)
		}

		if _, err := deps.AppService.MarkBrowserRunning(ctx, taskID); err != nil {
			return fmt.Errorf("%w: transition to browser running: %v", asynq.SkipRetry, err)
		}

		res, execErr := deps.BrowserExecutor.Execute(ctx, req)
		if execErr != nil {
			if deps.Logger != nil {
				deps.Logger.Error("browser execution failed; scheduling verification instead of retry",
					"task_id", taskID.String(),
					"application_id", appID.String(),
					"error", execErr,
				)
			}
			errMsg := execErr.Error()
			_ = deps.AppService.HandleBrowserResult(ctx, taskID, &domain.BrowserTaskResult{
				TaskID:        taskID,
				ApplicationID: appID,
				Status:        domain.BrowserTaskFailed,
				Submitted:     false,
				Error:         &errMsg,
			})
			if deps.Enqueuer != nil {
				_ = deps.Enqueuer.EnqueueApplicationVerify(ctx, appID, taskID)
			}
			return fmt.Errorf("%w: %v", asynq.SkipRetry, execErr)
		}

		if err := deps.AppService.HandleBrowserResult(ctx, taskID, res); err != nil {
			return fmt.Errorf("%w: handle browser result: %v", asynq.SkipRetry, err)
		}
		return nil
	}
}

func handleApplicationVerify(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p ApplicationVerifyPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		if deps.Logger != nil {
			deps.Logger.Info("verifying post-execution application state",
				"application_id", p.ApplicationID,
				"browser_task_id", p.BrowserTaskID,
			)
		}
		return nil
	}
}

func handleNotificationSend(deps WorkerDeps) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p NotificationPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		appID, err := uuid.Parse(p.ApplicationID)
		if err != nil {
			return fmt.Errorf("%w: invalid application_id", asynq.SkipRetry)
		}
		if deps.Notifier != nil {
			return deps.Notifier.Send(ctx, appID, p.EventType, p.Message)
		}
		return nil
	}
}
