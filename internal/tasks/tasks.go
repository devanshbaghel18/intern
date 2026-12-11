package tasks

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const (
	QueueCritical = "critical"
	QueueDefault  = "default"
	QueueLow      = "low"
)

// QueueWeights returns the Asynq server queue priority weights defined in docs/contracts/EVENTS.md.
func QueueWeights() map[string]int {
	return map[string]int{
		QueueCritical: 6,
		QueueDefault:  3,
		QueueLow:      1,
	}
}

const (
	TypeDiscoveryScanAll       = "discovery:scan_all"
	TypeDiscoveryScanCompany   = "discovery:scan_company"
	TypeJobVerifyFreshness     = "job:verify_freshness"
	TypeJobAssess              = "job:assess"
	TypeApplicationPrepare     = "application:prepare"
	TypeApplicationBrowserExec = "application:browser_exec"
	TypeApplicationVerify      = "application:verify"
	TypeNotificationSend       = "notification:send"
	TypeResumeExtract          = "resume:extract"
)

type ScanAllPayload struct {
	TriggeredBy string `json:"triggered_by"`
	RequestID   string `json:"request_id"`
}

type ScanCompanyPayload struct {
	CompanyID string `json:"company_id"`
	Force     bool   `json:"force"`
	RequestID string `json:"request_id"`
}

type VerifyFreshnessPayload struct {
	JobID string `json:"job_id"`
}

type AssessJobPayload struct {
	JobID       string `json:"job_id"`
	CandidateID string `json:"candidate_id"`
	Force       bool   `json:"force"`
}

type PrepareApplicationPayload struct {
	JobID       string `json:"job_id"`
	CandidateID string `json:"candidate_id"`
	Regenerate  bool   `json:"regenerate"`
}

type BrowserExecPayload struct {
	BrowserTaskID  string `json:"browser_task_id"`
	ApplicationID  string `json:"application_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

type ApplicationVerifyPayload struct {
	ApplicationID string `json:"application_id"`
	BrowserTaskID string `json:"browser_task_id"`
}

type NotificationPayload struct {
	ApplicationID string `json:"application_id"`
	EventType     string `json:"event_type"`
	Message       string `json:"message"`
}

type ResumeExtractPayload struct {
	TenantID         string `json:"tenant_id"`
	CandidateID      string `json:"candidate_id"`
	ResumeDocumentID string `json:"resume_document_id"`
}

func NewScanAllTask(triggeredBy, requestID string) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(ScanAllPayload{TriggeredBy: triggeredBy, RequestID: requestID})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeDiscoveryScanAll, b), []asynq.Option{
		asynq.Queue(QueueLow),
		asynq.Unique(5 * time.Minute),
		asynq.MaxRetry(2),
	}, nil
}

func NewScanCompanyTask(companyID uuid.UUID, force bool, requestID string, now time.Time) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(ScanCompanyPayload{
		CompanyID: companyID.String(),
		Force:     force,
		RequestID: requestID,
	})
	if err != nil {
		return nil, nil, err
	}
	opts := []asynq.Option{
		asynq.Queue(QueueLow),
		asynq.MaxRetry(3),
	}
	if !force {
		bucket := now.UTC().Truncate(15 * time.Minute).Format("200601021504")
		opts = append(opts, asynq.TaskID(fmt.Sprintf("scan_company:%s:%s", companyID.String(), bucket)))
	}
	return asynq.NewTask(TypeDiscoveryScanCompany, b), opts, nil
}

func NewVerifyFreshnessTask(jobID uuid.UUID) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(VerifyFreshnessPayload{JobID: jobID.String()})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeJobVerifyFreshness, b), []asynq.Option{
		asynq.Queue(QueueLow),
		asynq.MaxRetry(2),
	}, nil
}

func NewAssessJobTask(jobID, candidateID uuid.UUID, force bool) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(AssessJobPayload{
		JobID:       jobID.String(),
		CandidateID: candidateID.String(),
		Force:       force,
	})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeJobAssess, b), []asynq.Option{
		asynq.Queue(QueueDefault),
		asynq.MaxRetry(3),
	}, nil
}

func NewPrepareApplicationTask(jobID, candidateID uuid.UUID, regenerate bool) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(PrepareApplicationPayload{
		JobID:       jobID.String(),
		CandidateID: candidateID.String(),
		Regenerate:  regenerate,
	})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeApplicationPrepare, b), []asynq.Option{
		asynq.Queue(QueueDefault),
		asynq.MaxRetry(2),
	}, nil
}

// NewBrowserExecTask builds the browser execution task with MaxRetry(0) to prevent
// blind duplicate submissions on timeout or crash.
func NewBrowserExecTask(browserTaskID, applicationID uuid.UUID, idempotencyKey string) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(BrowserExecPayload{
		BrowserTaskID:  browserTaskID.String(),
		ApplicationID:  applicationID.String(),
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, nil, err
	}
	opts := []asynq.Option{
		asynq.Queue(QueueCritical),
		asynq.MaxRetry(0),
	}
	if idempotencyKey != "" {
		opts = append(opts, asynq.TaskID("browser_exec:"+idempotencyKey))
	}
	return asynq.NewTask(TypeApplicationBrowserExec, b), opts, nil
}

func NewApplicationVerifyTask(applicationID, browserTaskID uuid.UUID) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(ApplicationVerifyPayload{
		ApplicationID: applicationID.String(),
		BrowserTaskID: browserTaskID.String(),
	})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeApplicationVerify, b), []asynq.Option{
		asynq.Queue(QueueCritical),
		asynq.MaxRetry(2),
	}, nil
}

func NewNotificationTask(applicationID uuid.UUID, eventType, message string) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(NotificationPayload{
		ApplicationID: applicationID.String(),
		EventType:     eventType,
		Message:       message,
	})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeNotificationSend, b), []asynq.Option{
		asynq.Queue(QueueDefault),
		asynq.MaxRetry(3),
	}, nil
}

func NewResumeExtractTask(tenantID, candidateID, resumeDocumentID uuid.UUID) (*asynq.Task, []asynq.Option, error) {
	b, err := json.Marshal(ResumeExtractPayload{
		TenantID:         tenantID.String(),
		CandidateID:      candidateID.String(),
		ResumeDocumentID: resumeDocumentID.String(),
	})
	if err != nil {
		return nil, nil, err
	}
	return asynq.NewTask(TypeResumeExtract, b), []asynq.Option{
		asynq.Queue(QueueDefault),
		asynq.TaskID("resume_extract:" + resumeDocumentID.String()),
		asynq.MaxRetry(3),
	}, nil
}
