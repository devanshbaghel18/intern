package tasks

import (
	"context"
	"fmt"
	"time"

	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type enqueueClient interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
	Close() error
}

// AsynqEnqueuer implements domain.TaskEnqueuer backed by Asynq/Redis.
type AsynqEnqueuer struct {
	client enqueueClient
	nowFn  func() time.Time
}

// NewAsynqEnqueuer creates a new AsynqEnqueuer using Redis settings from Config.
func NewAsynqEnqueuer(cfg config.Config) *AsynqEnqueuer {
	client := asynq.NewClient(asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	return &AsynqEnqueuer{
		client: client,
		nowFn:  time.Now,
	}
}

func (e *AsynqEnqueuer) Close() error {
	if e.client != nil {
		return e.client.Close()
	}
	return nil
}

func (e *AsynqEnqueuer) EnqueueScanAll(ctx context.Context, triggeredBy, requestID string) error {
	task, opts, err := NewScanAllTask(triggeredBy, requestID)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueScanCompany(ctx context.Context, companyID uuid.UUID, force bool, requestID string) error {
	task, opts, err := NewScanCompanyTask(companyID, force, requestID, e.nowFn())
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueVerifyFreshness(ctx context.Context, jobID uuid.UUID) error {
	task, opts, err := NewVerifyFreshnessTask(jobID)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueAssessJob(ctx context.Context, jobID, candidateID uuid.UUID, force bool) error {
	task, opts, err := NewAssessJobTask(jobID, candidateID, force)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueuePrepareApplication(ctx context.Context, jobID, candidateID uuid.UUID, regenerate bool) error {
	task, opts, err := NewPrepareApplicationTask(jobID, candidateID, regenerate)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueBrowserExecution(ctx context.Context, browserTaskID, applicationID uuid.UUID, idempotencyKey string) error {
	task, opts, err := NewBrowserExecTask(browserTaskID, applicationID, idempotencyKey)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	if err != nil {
		return fmt.Errorf("enqueue browser execution: %w", err)
	}
	return nil
}

func (e *AsynqEnqueuer) EnqueueApplicationVerify(ctx context.Context, applicationID, browserTaskID uuid.UUID) error {
	task, opts, err := NewApplicationVerifyTask(applicationID, browserTaskID)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueNotification(ctx context.Context, applicationID uuid.UUID, eventType, message string) error {
	task, opts, err := NewNotificationTask(applicationID, eventType, message)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	return err
}

func (e *AsynqEnqueuer) EnqueueResumeExtract(ctx context.Context, tenantID, candidateID, resumeDocumentID uuid.UUID) error {
	task, opts, err := NewResumeExtractTask(tenantID, candidateID, resumeDocumentID)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, opts...)
	if err != nil {
		return fmt.Errorf("enqueue resume extract: %w", err)
	}
	return nil
}

var _ domain.TaskEnqueuer = (*AsynqEnqueuer)(nil)
