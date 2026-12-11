package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type recordingClient struct {
	tasks []*asynq.Task
	opts  [][]asynq.Option
}

func (r *recordingClient) EnqueueContext(_ context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	r.tasks = append(r.tasks, task)
	r.opts = append(r.opts, opts)
	return &asynq.TaskInfo{ID: "mock-id", Queue: "default"}, nil
}
func (r *recordingClient) Close() error { return nil }

func TestBrowserExecTaskHasMaxRetryZero(t *testing.T) {
	rec := &recordingClient{}
	enq := &AsynqEnqueuer{client: rec, nowFn: time.Now}

	taskID := uuid.New()
	appID := uuid.New()
	if err := enq.EnqueueBrowserExecution(context.Background(), taskID, appID, "idem-1"); err != nil {
		t.Fatalf("enqueue failed: %v", err)
	}
	if len(rec.tasks) != 1 || rec.tasks[0].Type() != TypeApplicationBrowserExec {
		t.Fatalf("expected browser_exec task")
	}

	hasMaxRetryZero := false
	hasCriticalQueue := false
	for _, opt := range rec.opts[0] {
		if opt.Type() == asynq.MaxRetryOpt && opt.Value() == 0 {
			hasMaxRetryZero = true
		}
		if opt.Type() == asynq.QueueOpt && opt.Value() == QueueCritical {
			hasCriticalQueue = true
		}
	}
	if !hasMaxRetryZero {
		t.Fatal("CRITICAL: application:browser_exec MUST set MaxRetry(0)")
	}
	if !hasCriticalQueue {
		t.Fatal("application:browser_exec must use critical queue")
	}
}

type mockBrowserExec struct {
	err error
	res *domain.BrowserTaskResult
}

func (m *mockBrowserExec) Execute(context.Context, domain.BrowserTaskRequest) (*domain.BrowserTaskResult, error) {
	return m.res, m.err
}
func (m *mockBrowserExec) Health(context.Context) error { return nil }

type mockTaskStore struct {
	app  *domain.Application
	bt   *domain.BrowserTask
	ev   []domain.ApplicationEvent
	logs []domain.AuditLog
}

func (m *mockTaskStore) WithTx(_ context.Context, fn func(domain.Store) error) error { return fn(m) }
func (m *mockTaskStore) Ping(context.Context) error                                  { return nil }
func (m *mockTaskStore) Auth() domain.AuthStore                                      { return nil }
func (m *mockTaskStore) Tenants() domain.TenantStore                                 { return nil }
func (m *mockTaskStore) Onboarding() domain.OnboardingStore                          { return nil }
func (m *mockTaskStore) Candidates() domain.CandidateStore                           { return nil }
func (m *mockTaskStore) Resumes() domain.ResumeStore                                 { return nil }
func (m *mockTaskStore) Companies() domain.CompanyStore                              { return nil }
func (m *mockTaskStore) Jobs() domain.JobStore                                       { return nil }
func (m *mockTaskStore) Assessments() domain.AssessmentStore                         { return nil }
func (m *mockTaskStore) Applications() domain.ApplicationStore                       { return m }
func (m *mockTaskStore) BrowserTasks() domain.BrowserTaskStore                       { return m }
func (m *mockTaskStore) Audit() domain.AuditStore                                    { return m }

func (m *mockTaskStore) ListApplications(context.Context, uuid.UUID, domain.ApplicationFilter) ([]domain.Application, int, error) {
	return nil, 0, nil
}
func (m *mockTaskStore) GetApplication(context.Context, uuid.UUID) (*domain.Application, error) {
	cp := *m.app
	return &cp, nil
}
func (m *mockTaskStore) GetApplicationByJobCandidate(context.Context, uuid.UUID, uuid.UUID) (*domain.Application, error) {
	return nil, domain.ErrNotFound
}
func (m *mockTaskStore) CreateApplication(context.Context, *domain.Application) error { return nil }
func (m *mockTaskStore) UpdateApplication(_ context.Context, app *domain.Application) error {
	cp := *app
	m.app = &cp
	return nil
}
func (m *mockTaskStore) GetApplicationStats(context.Context, uuid.UUID) (*domain.ApplicationStats, error) {
	return &domain.ApplicationStats{}, nil
}
func (m *mockTaskStore) ListAnswers(context.Context, uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}
func (m *mockTaskStore) ListBankAnswers(context.Context, uuid.UUID) ([]domain.ApplicationAnswer, error) {
	return nil, nil
}
func (m *mockTaskStore) UpsertAnswer(context.Context, *domain.ApplicationAnswer) error { return nil }
func (m *mockTaskStore) AppendEvent(_ context.Context, ev *domain.ApplicationEvent) error {
	m.ev = append(m.ev, *ev)
	return nil
}
func (m *mockTaskStore) ListEvents(context.Context, uuid.UUID) ([]domain.ApplicationEvent, error) {
	return m.ev, nil
}
func (m *mockTaskStore) CreateSubmissionAuthorization(context.Context, *domain.SubmissionAuthorization) error {
	return nil
}
func (m *mockTaskStore) GetValidAuthorization(context.Context, uuid.UUID, string) (*domain.SubmissionAuthorization, error) {
	return nil, domain.ErrNotFound
}
func (m *mockTaskStore) MarkAuthorizationUsed(context.Context, uuid.UUID) error { return nil }
func (m *mockTaskStore) CreateTask(context.Context, *domain.BrowserTask) error  { return nil }
func (m *mockTaskStore) GetTask(context.Context, uuid.UUID) (*domain.BrowserTask, error) {
	cp := *m.bt
	return &cp, nil
}
func (m *mockTaskStore) GetLatestForApplication(context.Context, uuid.UUID) (*domain.BrowserTask, error) {
	return m.bt, nil
}
func (m *mockTaskStore) UpdateTaskResult(_ context.Context, task *domain.BrowserTask) error {
	cp := *task
	m.bt = &cp
	return nil
}
func (m *mockTaskStore) Record(_ context.Context, entry *domain.AuditLog) error {
	m.logs = append(m.logs, *entry)
	return nil
}
func (m *mockTaskStore) ListRecent(context.Context, int) ([]domain.AuditLog, error) {
	return m.logs, nil
}

func TestHandleBrowserExecEnqueuesVerifyOnFailure(t *testing.T) {
	appID := uuid.New()
	taskID := uuid.New()
	reqBytes, _ := json.Marshal(domain.BrowserTaskRequest{
		TaskID:        taskID,
		ApplicationID: appID,
		ExecutionMode: domain.ModeAuto,
	})
	st := &mockTaskStore{
		app: &domain.Application{
			ID:     appID,
			Status: domain.AppStatusBrowserQueued,
		},
		bt: &domain.BrowserTask{
			ID:            taskID,
			ApplicationID: appID,
			Status:        domain.BrowserTaskPending,
			Payload:       reqBytes,
		},
	}
	rec := &recordingClient{}
	enq := &AsynqEnqueuer{client: rec, nowFn: time.Now}
	appSvc := application.NewService(st, enq)

	mux := NewWorkerMux(WorkerDeps{
		Store:           st,
		Enqueuer:        enq,
		AppService:      appSvc,
		BrowserExecutor: &mockBrowserExec{err: errors.New("timeout waiting for confirmation")},
	})

	task, _, err := NewBrowserExecTask(taskID, appID, "idem-1")
	if err != nil {
		t.Fatalf("new task failed: %v", err)
	}
	err = mux.ProcessTask(context.Background(), task)
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("expected SkipRetry error, got %v", err)
	}
	if st.app.Status != domain.AppStatusSubmissionFailed {
		t.Fatalf("expected SUBMISSION_FAILED, got %s", st.app.Status)
	}
	if len(rec.tasks) != 1 || rec.tasks[0].Type() != TypeApplicationVerify {
		t.Fatalf("expected application:verify task to be enqueued on failure")
	}
}
