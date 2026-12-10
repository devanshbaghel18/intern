package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type applicationStore struct {
	store *PGStore
	db    DBTX
}

var _ domain.ApplicationStore = (*applicationStore)(nil)

func (s *applicationStore) ListApplications(ctx context.Context, candidateID uuid.UUID, filter domain.ApplicationFilter) ([]domain.Application, int, error) {
	clauses := []string{"a.candidate_id = $1"}
	args := []any{candidateID}
	argPos := 2

	joins := ""
	if filter.Status != nil {
		clauses = append(clauses, fmt.Sprintf("a.status = $%d", argPos))
		args = append(args, string(*filter.Status))
		argPos++
	}
	if filter.CompanyID != nil {
		joins = "JOIN jobs j ON j.id = a.job_id"
		clauses = append(clauses, fmt.Sprintf("j.company_id = $%d", argPos))
		args = append(args, *filter.CompanyID)
		argPos++
	}

	whereSQL := strings.Join(clauses, " AND ")

	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM applications a %s WHERE %s`, joins, whereSQL)
	if err := s.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, mapDBError(err)
	}

	limit := clampLimit(filter.Limit, 20, 200)
	offset := clampOffset(filter.Offset)
	listArgs := append(args, limit, offset)

	listSQL := fmt.Sprintf(`
		SELECT a.id, a.job_id, a.candidate_id, a.assessment_id, a.resume_version_id,
		       a.status, a.execution_mode, a.cover_letter, a.tailoring_notes, a.warnings,
		       a.unknown_fields, a.confirmation_ref, a.confirmation_evidence,
		       a.submitted_at, a.created_at, a.updated_at
		FROM applications a
		%s
		WHERE %s
		ORDER BY a.created_at DESC
		LIMIT $%d OFFSET $%d
	`, joins, whereSQL, argPos, argPos+1)

	rows, err := s.db.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	defer rows.Close()

	apps := []domain.Application{}
	for rows.Next() {
		a, err := scanApplicationRow(rows)
		if err != nil {
			return nil, 0, mapDBError(err)
		}
		apps = append(apps, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapDBError(err)
	}
	return apps, total, nil
}

func (s *applicationStore) GetApplication(ctx context.Context, id uuid.UUID) (*domain.Application, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, job_id, candidate_id, assessment_id, resume_version_id,
		       status, execution_mode, cover_letter, tailoring_notes, warnings,
		       unknown_fields, confirmation_ref, confirmation_evidence,
		       submitted_at, created_at, updated_at
		FROM applications
		WHERE id = $1
	`, id)
	a, err := scanApplicationRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return a, nil
}

func (s *applicationStore) GetApplicationByJobCandidate(ctx context.Context, jobID, candidateID uuid.UUID) (*domain.Application, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, job_id, candidate_id, assessment_id, resume_version_id,
		       status, execution_mode, cover_letter, tailoring_notes, warnings,
		       unknown_fields, confirmation_ref, confirmation_evidence,
		       submitted_at, created_at, updated_at
		FROM applications
		WHERE job_id = $1 AND candidate_id = $2
	`, jobID, candidateID)
	a, err := scanApplicationRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return a, nil
}

func (s *applicationStore) CreateApplication(ctx context.Context, app *domain.Application) error {
	if app == nil {
		return fmt.Errorf("%w: application must not be nil", domain.ErrInvalidInput)
	}
	if app.ID == uuid.Nil {
		app.ID = uuid.New()
	}
	if app.Status == "" {
		app.Status = domain.AppStatusPrepared
	}
	if app.ExecutionMode == "" {
		app.ExecutionMode = domain.ModeAssisted
	}
	app.TailoringNotes = defaultJSON(app.TailoringNotes, "{}")
	app.UnknownFields = defaultJSON(app.UnknownFields, "[]")
	app.ConfirmationEvidence = defaultJSON(app.ConfirmationEvidence, "{}")
	app.Warnings = nonNilStrings(app.Warnings)

	err := s.db.QueryRow(ctx, `
		INSERT INTO applications (
			id, job_id, candidate_id, assessment_id, resume_version_id,
			status, execution_mode, cover_letter, tailoring_notes, warnings,
			unknown_fields, confirmation_ref, confirmation_evidence, submitted_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14
		)
		RETURNING created_at, updated_at
	`,
		app.ID, app.JobID, app.CandidateID, app.AssessmentID, app.ResumeVersionID,
		app.Status, app.ExecutionMode, app.CoverLetter, app.TailoringNotes, app.Warnings,
		app.UnknownFields, app.ConfirmationRef, app.ConfirmationEvidence, app.SubmittedAt,
	).Scan(&app.CreatedAt, &app.UpdatedAt)
	return mapDBError(err)
}

func (s *applicationStore) UpdateApplication(ctx context.Context, app *domain.Application) error {
	if app == nil {
		return fmt.Errorf("%w: application must not be nil", domain.ErrInvalidInput)
	}
	app.TailoringNotes = defaultJSON(app.TailoringNotes, "{}")
	app.UnknownFields = defaultJSON(app.UnknownFields, "[]")
	app.ConfirmationEvidence = defaultJSON(app.ConfirmationEvidence, "{}")
	app.Warnings = nonNilStrings(app.Warnings)

	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		var existingStatus domain.ApplicationStatus
		if err := txDB.QueryRow(ctx, `
			SELECT status
			FROM applications
			WHERE id = $1
			FOR UPDATE
		`, app.ID).Scan(&existingStatus); err != nil {
			return mapDBError(err)
		}

		if existingStatus != app.Status && !domain.CanTransitionApplication(existingStatus, app.Status) {
			return fmt.Errorf("%w: %s -> %s", domain.ErrInvalidStateTransition, existingStatus, app.Status)
		}

		err := txDB.QueryRow(ctx, `
			UPDATE applications
			SET assessment_id = $2,
			    resume_version_id = $3,
			    status = $4,
			    execution_mode = $5,
			    cover_letter = $6,
			    tailoring_notes = $7,
			    warnings = $8,
			    unknown_fields = $9,
			    confirmation_ref = $10,
			    confirmation_evidence = $11,
			    submitted_at = $12,
			    updated_at = now()
			WHERE id = $1
			RETURNING updated_at
		`,
			app.ID, app.AssessmentID, app.ResumeVersionID, app.Status, app.ExecutionMode,
			app.CoverLetter, app.TailoringNotes, app.Warnings, app.UnknownFields,
			app.ConfirmationRef, app.ConfirmationEvidence, app.SubmittedAt,
		).Scan(&app.UpdatedAt)
		return mapDBError(err)
	})
}

func (s *applicationStore) GetApplicationStats(ctx context.Context, candidateID uuid.UUID) (*domain.ApplicationStats, error) {
	var stats domain.ApplicationStats
	err := s.db.QueryRow(ctx, `
		SELECT
			COUNT(*)::int AS total,
			COUNT(*) FILTER (WHERE status = 'PREPARED')::int AS prepared,
			COUNT(*) FILTER (WHERE status = 'AWAITING_APPROVAL')::int AS awaiting_approval,
			COUNT(*) FILTER (WHERE status = 'APPROVED')::int AS approved,
			COUNT(*) FILTER (WHERE status = 'SUBMITTED')::int AS submitted,
			COUNT(*) FILTER (WHERE status = 'SUBMISSION_FAILED')::int AS submission_failed,
			COUNT(*) FILTER (WHERE status = 'NEEDS_HUMAN_INTERVENTION')::int AS needs_human_intervention,
			COUNT(*) FILTER (WHERE status = 'INTERVIEW')::int AS interview,
			COUNT(*) FILTER (WHERE status = 'OFFER')::int AS offer,
			COUNT(*) FILTER (WHERE status IN ('REJECTED', 'OUTCOME_REJECTED'))::int AS rejected,
			COUNT(*) FILTER (WHERE submitted_at >= date_trunc('day', now()))::int AS submitted_today
		FROM applications
		WHERE candidate_id = $1
	`, candidateID).Scan(
		&stats.Total,
		&stats.Prepared,
		&stats.AwaitingApproval,
		&stats.Approved,
		&stats.Submitted,
		&stats.SubmissionFailed,
		&stats.NeedsHumanIntervention,
		&stats.Interview,
		&stats.Offer,
		&stats.Rejected,
		&stats.SubmittedToday,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &stats, nil
}

func (s *applicationStore) ListAnswers(ctx context.Context, applicationID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, application_id, candidate_id, question_key, question_text, answer_text,
		       classification, supporting_fact_ids, source, model_version, prompt_version,
		       confidence, human_approved, approved_at, is_bank_entry, created_at, updated_at
		FROM application_answers
		WHERE application_id = $1
		ORDER BY created_at ASC, id ASC
	`, applicationID)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	answers := []domain.ApplicationAnswer{}
	for rows.Next() {
		a, err := scanAnswerRow(rows)
		if err != nil {
			return nil, mapDBError(err)
		}
		answers = append(answers, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return answers, nil
}

func (s *applicationStore) ListBankAnswers(ctx context.Context, candidateID uuid.UUID) ([]domain.ApplicationAnswer, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, application_id, candidate_id, question_key, question_text, answer_text,
		       classification, supporting_fact_ids, source, model_version, prompt_version,
		       confidence, human_approved, approved_at, is_bank_entry, created_at, updated_at
		FROM application_answers
		WHERE candidate_id = $1 AND is_bank_entry = true
		ORDER BY updated_at DESC, id ASC
	`, candidateID)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	answers := []domain.ApplicationAnswer{}
	for rows.Next() {
		a, err := scanAnswerRow(rows)
		if err != nil {
			return nil, mapDBError(err)
		}
		answers = append(answers, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return answers, nil
}

func (s *applicationStore) UpsertAnswer(ctx context.Context, ans *domain.ApplicationAnswer) error {
	if ans == nil {
		return fmt.Errorf("%w: answer must not be nil", domain.ErrInvalidInput)
	}
	if ans.SupportingFactIDs == nil {
		ans.SupportingFactIDs = []uuid.UUID{}
	}

	if ans.ID != uuid.Nil {
		err := s.db.QueryRow(ctx, `
			UPDATE application_answers
			SET application_id = $2,
			    candidate_id = $3,
			    question_key = $4,
			    question_text = $5,
			    answer_text = $6,
			    classification = $7,
			    supporting_fact_ids = $8,
			    source = $9,
			    model_version = $10,
			    prompt_version = $11,
			    confidence = $12,
			    human_approved = $13,
			    approved_at = $14,
			    is_bank_entry = $15,
			    updated_at = now()
			WHERE id = $1
			RETURNING created_at, updated_at
		`,
			ans.ID, ans.ApplicationID, ans.CandidateID, ans.QuestionKey, ans.QuestionText,
			ans.AnswerText, ans.Classification, ans.SupportingFactIDs, ans.Source,
			ans.ModelVersion, ans.PromptVersion, ans.Confidence, ans.HumanApproved,
			ans.ApprovedAt, ans.IsBankEntry,
		).Scan(&ans.CreatedAt, &ans.UpdatedAt)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return mapDBError(err)
		}
	} else {
		ans.ID = uuid.New()
	}

	var conflictClause string
	switch {
	case ans.ApplicationID != nil:
		conflictClause = `ON CONFLICT (application_id, question_key) WHERE application_id IS NOT NULL DO UPDATE SET`
	case ans.IsBankEntry:
		conflictClause = `ON CONFLICT (candidate_id, question_key) WHERE application_id IS NULL AND is_bank_entry = true DO UPDATE SET`
	default:
		conflictClause = `ON CONFLICT (id) DO UPDATE SET`
	}

	query := fmt.Sprintf(`
		INSERT INTO application_answers (
			id, application_id, candidate_id, question_key, question_text, answer_text,
			classification, supporting_fact_ids, source, model_version, prompt_version,
			confidence, human_approved, approved_at, is_bank_entry
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15
		)
		%s
			question_text = EXCLUDED.question_text,
			answer_text = EXCLUDED.answer_text,
			classification = EXCLUDED.classification,
			supporting_fact_ids = EXCLUDED.supporting_fact_ids,
			source = EXCLUDED.source,
			model_version = EXCLUDED.model_version,
			prompt_version = EXCLUDED.prompt_version,
			confidence = EXCLUDED.confidence,
			human_approved = EXCLUDED.human_approved,
			approved_at = EXCLUDED.approved_at,
			is_bank_entry = EXCLUDED.is_bank_entry,
			updated_at = now()
		RETURNING id, created_at, updated_at
	`, conflictClause)

	err := s.db.QueryRow(ctx, query,
		ans.ID, ans.ApplicationID, ans.CandidateID, ans.QuestionKey, ans.QuestionText,
		ans.AnswerText, ans.Classification, ans.SupportingFactIDs, ans.Source,
		ans.ModelVersion, ans.PromptVersion, ans.Confidence, ans.HumanApproved,
		ans.ApprovedAt, ans.IsBankEntry,
	).Scan(&ans.ID, &ans.CreatedAt, &ans.UpdatedAt)
	return mapDBError(err)
}

func (s *applicationStore) AppendEvent(ctx context.Context, event *domain.ApplicationEvent) error {
	if event == nil {
		return fmt.Errorf("%w: event must not be nil", domain.ErrInvalidInput)
	}
	if event.ID == uuid.Nil {
		event.ID = uuid.New()
	}
	event.Metadata = defaultJSON(event.Metadata, "{}")

	err := s.db.QueryRow(ctx, `
		INSERT INTO application_events (
			id, application_id, event_type, from_status, to_status,
			actor_type, actor_id, message, metadata
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9
		)
		RETURNING created_at
	`,
		event.ID, event.ApplicationID, event.EventType, event.FromStatus, event.ToStatus,
		event.ActorType, event.ActorID, event.Message, event.Metadata,
	).Scan(&event.CreatedAt)
	return mapDBError(err)
}

func (s *applicationStore) ListEvents(ctx context.Context, applicationID uuid.UUID) ([]domain.ApplicationEvent, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, application_id, event_type, from_status, to_status,
		       actor_type, actor_id, message, metadata, created_at
		FROM application_events
		WHERE application_id = $1
		ORDER BY created_at ASC, id ASC
	`, applicationID)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	events := []domain.ApplicationEvent{}
	for rows.Next() {
		var e domain.ApplicationEvent
		var metaRaw []byte
		if err := rows.Scan(
			&e.ID, &e.ApplicationID, &e.EventType, &e.FromStatus, &e.ToStatus,
			&e.ActorType, &e.ActorID, &e.Message, &metaRaw, &e.CreatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		e.Metadata = defaultJSON(metaRaw, "{}")
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return events, nil
}

func (s *applicationStore) CreateSubmissionAuthorization(ctx context.Context, authz *domain.SubmissionAuthorization) error {
	if authz == nil {
		return fmt.Errorf("%w: authorization must not be nil", domain.ErrInvalidInput)
	}
	if authz.ID == uuid.Nil {
		authz.ID = uuid.New()
	}
	authz.PolicySnapshot = defaultJSON(authz.PolicySnapshot, "{}")

	err := s.db.QueryRow(ctx, `
		INSERT INTO submission_authorizations (
			id, application_id, browser_task_id, authorized_by, authorization_type,
			token_hash, expires_at, used_at, revoked_at, policy_snapshot
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10
		)
		RETURNING created_at
	`,
		authz.ID, authz.ApplicationID, authz.BrowserTaskID, authz.AuthorizedBy,
		authz.AuthorizationType, authz.TokenHash, authz.ExpiresAt,
		authz.UsedAt, authz.RevokedAt, authz.PolicySnapshot,
	).Scan(&authz.CreatedAt)
	return mapDBError(err)
}

func (s *applicationStore) GetValidAuthorization(ctx context.Context, applicationID uuid.UUID, tokenHash string) (*domain.SubmissionAuthorization, error) {
	var a domain.SubmissionAuthorization
	var policyRaw []byte
	err := s.db.QueryRow(ctx, `
		SELECT id, application_id, browser_task_id, authorized_by, authorization_type,
		       token_hash, expires_at, used_at, revoked_at, policy_snapshot, created_at
		FROM submission_authorizations
		WHERE application_id = $1
		  AND token_hash = $2
		  AND used_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > now()
	`, applicationID, tokenHash).Scan(
		&a.ID, &a.ApplicationID, &a.BrowserTaskID, &a.AuthorizedBy, &a.AuthorizationType,
		&a.TokenHash, &a.ExpiresAt, &a.UsedAt, &a.RevokedAt, &policyRaw, &a.CreatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	a.PolicySnapshot = defaultJSON(policyRaw, "{}")
	return &a, nil
}

func (s *applicationStore) MarkAuthorizationUsed(ctx context.Context, authzID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE submission_authorizations
		SET used_at = now()
		WHERE id = $1
		  AND used_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > now()
	`, authzID)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	var (
		usedAt    *time.Time
		revokedAt *time.Time
		expiresAt time.Time
	)
	err = s.db.QueryRow(ctx, `
		SELECT used_at, revoked_at, expires_at
		FROM submission_authorizations
		WHERE id = $1
	`, authzID).Scan(&usedAt, &revokedAt, &expiresAt)
	if err != nil {
		return mapDBError(err)
	}
	return fmt.Errorf("%w: authorization is already used, revoked, or expired", domain.ErrConflict)
}

func scanApplicationRow(scanner rowScanner) (*domain.Application, error) {
	var a domain.Application
	var tailoringRaw, unknownRaw, confRaw []byte
	err := scanner.Scan(
		&a.ID, &a.JobID, &a.CandidateID, &a.AssessmentID, &a.ResumeVersionID,
		&a.Status, &a.ExecutionMode, &a.CoverLetter, &tailoringRaw, &a.Warnings,
		&unknownRaw, &a.ConfirmationRef, &confRaw,
		&a.SubmittedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	a.TailoringNotes = defaultJSON(tailoringRaw, "{}")
	a.UnknownFields = defaultJSON(unknownRaw, "[]")
	a.ConfirmationEvidence = defaultJSON(confRaw, "{}")
	a.Warnings = nonNilStrings(a.Warnings)
	return &a, nil
}

func scanAnswerRow(scanner rowScanner) (*domain.ApplicationAnswer, error) {
	var a domain.ApplicationAnswer
	err := scanner.Scan(
		&a.ID, &a.ApplicationID, &a.CandidateID, &a.QuestionKey, &a.QuestionText,
		&a.AnswerText, &a.Classification, &a.SupportingFactIDs, &a.Source,
		&a.ModelVersion, &a.PromptVersion, &a.Confidence, &a.HumanApproved,
		&a.ApprovedAt, &a.IsBankEntry, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if a.SupportingFactIDs == nil {
		a.SupportingFactIDs = []uuid.UUID{}
	}
	return &a, nil
}
