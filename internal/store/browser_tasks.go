package store

import (
	"context"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type browserTaskStore struct {
	db DBTX
}

var _ domain.BrowserTaskStore = (*browserTaskStore)(nil)

func (s *browserTaskStore) CreateTask(ctx context.Context, task *domain.BrowserTask) error {
	if task == nil {
		return fmt.Errorf("%w: browser task must not be nil", domain.ErrInvalidInput)
	}
	if task.ID == uuid.Nil {
		task.ID = uuid.New()
	}
	if task.Status == "" {
		task.Status = domain.BrowserTaskPending
	}
	task.Payload = defaultJSON(task.Payload, "{}")
	task.Result = defaultJSON(task.Result, "{}")
	task.ScreenshotPaths = nonNilStrings(task.ScreenshotPaths)

	err := s.db.QueryRow(ctx, `
		INSERT INTO browser_tasks (
			id, application_id, idempotency_key, execution_mode, target_url, expected_domain,
			status, intervention_reason, payload, result, screenshot_paths,
			expires_at, started_at, completed_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14
		)
		RETURNING created_at, updated_at
	`,
		task.ID, task.ApplicationID, task.IdempotencyKey, task.ExecutionMode, task.TargetURL,
		task.ExpectedDomain, task.Status, task.InterventionReason, task.Payload, task.Result,
		task.ScreenshotPaths, task.ExpiresAt, task.StartedAt, task.CompletedAt,
	).Scan(&task.CreatedAt, &task.UpdatedAt)
	return mapDBError(err)
}

func (s *browserTaskStore) GetTask(ctx context.Context, id uuid.UUID) (*domain.BrowserTask, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, application_id, idempotency_key, execution_mode, target_url, expected_domain,
		       status, intervention_reason, payload, result, screenshot_paths,
		       expires_at, started_at, completed_at, created_at, updated_at
		FROM browser_tasks
		WHERE id = $1
	`, id)
	t, err := scanBrowserTaskRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return t, nil
}

func (s *browserTaskStore) GetLatestForApplication(ctx context.Context, applicationID uuid.UUID) (*domain.BrowserTask, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, application_id, idempotency_key, execution_mode, target_url, expected_domain,
		       status, intervention_reason, payload, result, screenshot_paths,
		       expires_at, started_at, completed_at, created_at, updated_at
		FROM browser_tasks
		WHERE application_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, applicationID)
	t, err := scanBrowserTaskRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return t, nil
}

func (s *browserTaskStore) UpdateTaskResult(ctx context.Context, task *domain.BrowserTask) error {
	if task == nil {
		return fmt.Errorf("%w: browser task must not be nil", domain.ErrInvalidInput)
	}
	task.Result = defaultJSON(task.Result, "{}")
	task.ScreenshotPaths = nonNilStrings(task.ScreenshotPaths)

	err := s.db.QueryRow(ctx, `
		UPDATE browser_tasks
		SET status = $2,
		    intervention_reason = $3,
		    result = $4,
		    screenshot_paths = $5,
		    started_at = COALESCE($6, started_at),
		    completed_at = COALESCE($7, completed_at),
		    updated_at = now()
		WHERE id = $1
		RETURNING updated_at
	`,
		task.ID, task.Status, task.InterventionReason, task.Result,
		task.ScreenshotPaths, task.StartedAt, task.CompletedAt,
	).Scan(&task.UpdatedAt)
	return mapDBError(err)
}

func scanBrowserTaskRow(scanner rowScanner) (*domain.BrowserTask, error) {
	var t domain.BrowserTask
	var payloadRaw, resultRaw []byte
	err := scanner.Scan(
		&t.ID, &t.ApplicationID, &t.IdempotencyKey, &t.ExecutionMode, &t.TargetURL,
		&t.ExpectedDomain, &t.Status, &t.InterventionReason, &payloadRaw, &resultRaw,
		&t.ScreenshotPaths, &t.ExpiresAt, &t.StartedAt, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	t.Payload = defaultJSON(payloadRaw, "{}")
	t.Result = defaultJSON(resultRaw, "{}")
	t.ScreenshotPaths = nonNilStrings(t.ScreenshotPaths)
	return &t, nil
}
