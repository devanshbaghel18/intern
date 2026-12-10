package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type jobStore struct {
	store *PGStore
	db    DBTX
}

var _ domain.JobStore = (*jobStore)(nil)

func (s *jobStore) UpsertJobFromSource(ctx context.Context, source *domain.JobSource, job *domain.Job) (*domain.Job, bool, error) {
	if source == nil || job == nil {
		return nil, false, fmt.Errorf("%w: source and job must not be nil", domain.ErrInvalidInput)
	}

	var (
		storedJob *domain.Job
		created   bool
	)
	err := s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db

		if source.ID == uuid.Nil {
			source.ID = uuid.New()
		}
		if source.SourceStatus == "" {
			source.SourceStatus = "active"
		}
		source.RawPayload = defaultJSON(source.RawPayload, "{}")

		if err := txDB.QueryRow(ctx, `
			INSERT INTO job_sources (
				id, company_id, source_type, external_job_id, source_url,
				raw_payload, payload_hash, http_etag, source_status
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9
			)
			ON CONFLICT (company_id, source_type, external_job_id) DO UPDATE SET
				source_url = EXCLUDED.source_url,
				raw_payload = EXCLUDED.raw_payload,
				payload_hash = EXCLUDED.payload_hash,
				http_etag = EXCLUDED.http_etag,
				last_seen_at = now(),
				last_checked_at = now(),
				source_status = EXCLUDED.source_status,
				updated_at = now()
			RETURNING id, last_seen_at, last_checked_at, created_at, updated_at
		`,
			source.ID, source.CompanyID, source.SourceType, source.ExternalJobID, source.SourceURL,
			source.RawPayload, source.PayloadHash, source.HTTPEtag, source.SourceStatus,
		).Scan(&source.ID, &source.LastSeenAt, &source.LastCheckedAt, &source.CreatedAt, &source.UpdatedAt); err != nil {
			return mapDBError(err)
		}

		if job.ID == uuid.Nil {
			job.ID = uuid.New()
		}
		if job.CompanyID == uuid.Nil {
			job.CompanyID = source.CompanyID
		}
		if job.PrimarySourceID == nil {
			srcID := source.ID
			job.PrimarySourceID = &srcID
		}
		if job.WorkMode == "" {
			job.WorkMode = domain.WorkModeUnknown
		}
		if job.JobType == "" {
			job.JobType = domain.JobTypeUnknown
		}
		if job.PublicationStatus == "" {
			job.PublicationStatus = domain.PubStatusActive
		}
		if job.VerificationStatus == "" {
			job.VerificationStatus = domain.VerificationVerified
		}
		job.NormalizedLocations = nonNilStrings(job.NormalizedLocations)
		job.EligibleAcademicYears = nonNilInts(job.EligibleAcademicYears)
		job.EligibleGraduationYears = nonNilInts(job.EligibleGraduationYears)
		job.RequiredSkills = nonNilStrings(job.RequiredSkills)
		job.PreferredSkills = nonNilStrings(job.PreferredSkills)
		job.RawMetadata = defaultJSON(job.RawMetadata, "{}")

		var out domain.Job
		var rawMeta []byte
		err := txDB.QueryRow(ctx, `
			INSERT INTO jobs (
				id, company_id, primary_source_id, dedupe_key, title, normalized_role_category,
				description, official_job_url, application_url, location_raw, normalized_locations,
				work_mode, job_type, stipend_amount, stipend_currency, stipend_period,
				eligible_academic_years, eligible_graduation_years, required_experience_months,
				required_skills, preferred_skills, posting_date, deadline,
				publication_status, verification_status, content_hash, raw_metadata
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16,
				$17, $18, $19,
				$20, $21, $22, $23,
				$24, $25, $26, $27
			)
			ON CONFLICT (dedupe_key) DO UPDATE SET
				primary_source_id = COALESCE(jobs.primary_source_id, EXCLUDED.primary_source_id),
				title = EXCLUDED.title,
				normalized_role_category = EXCLUDED.normalized_role_category,
				description = EXCLUDED.description,
				official_job_url = EXCLUDED.official_job_url,
				application_url = EXCLUDED.application_url,
				location_raw = EXCLUDED.location_raw,
				normalized_locations = EXCLUDED.normalized_locations,
				work_mode = EXCLUDED.work_mode,
				job_type = EXCLUDED.job_type,
				stipend_amount = EXCLUDED.stipend_amount,
				stipend_currency = EXCLUDED.stipend_currency,
				stipend_period = EXCLUDED.stipend_period,
				eligible_academic_years = EXCLUDED.eligible_academic_years,
				eligible_graduation_years = EXCLUDED.eligible_graduation_years,
				required_experience_months = EXCLUDED.required_experience_months,
				required_skills = EXCLUDED.required_skills,
				preferred_skills = EXCLUDED.preferred_skills,
				posting_date = EXCLUDED.posting_date,
				deadline = EXCLUDED.deadline,
				publication_status = EXCLUDED.publication_status,
				verification_status = EXCLUDED.verification_status,
				last_verified_at = now(),
				content_hash = EXCLUDED.content_hash,
				raw_metadata = EXCLUDED.raw_metadata,
				updated_at = now()
			RETURNING
				id, company_id, primary_source_id, dedupe_key, title, normalized_role_category,
				description, official_job_url, application_url, location_raw, normalized_locations,
				work_mode, job_type, stipend_amount, stipend_currency, stipend_period,
				eligible_academic_years, eligible_graduation_years, required_experience_months,
				required_skills, preferred_skills, posting_date, deadline,
				publication_status, verification_status, last_verified_at, content_hash,
				raw_metadata, created_at, updated_at, (xmax = 0) AS inserted
		`,
			job.ID, job.CompanyID, job.PrimarySourceID, job.DedupeKey, job.Title, job.NormalizedRoleCategory,
			job.Description, job.OfficialJobURL, job.ApplicationURL, job.LocationRaw, job.NormalizedLocations,
			job.WorkMode, job.JobType, job.StipendAmount, job.StipendCurrency, job.StipendPeriod,
			job.EligibleAcademicYears, job.EligibleGraduationYears, job.RequiredExperienceMonths,
			job.RequiredSkills, job.PreferredSkills, job.PostingDate, job.Deadline,
			job.PublicationStatus, job.VerificationStatus, job.ContentHash, job.RawMetadata,
		).Scan(
			&out.ID, &out.CompanyID, &out.PrimarySourceID, &out.DedupeKey, &out.Title, &out.NormalizedRoleCategory,
			&out.Description, &out.OfficialJobURL, &out.ApplicationURL, &out.LocationRaw, &out.NormalizedLocations,
			&out.WorkMode, &out.JobType, &out.StipendAmount, &out.StipendCurrency, &out.StipendPeriod,
			&out.EligibleAcademicYears, &out.EligibleGraduationYears, &out.RequiredExperienceMonths,
			&out.RequiredSkills, &out.PreferredSkills, &out.PostingDate, &out.Deadline,
			&out.PublicationStatus, &out.VerificationStatus, &out.LastVerifiedAt, &out.ContentHash,
			&rawMeta, &out.CreatedAt, &out.UpdatedAt, &created,
		)
		if err != nil {
			return mapDBError(err)
		}
		out.RawMetadata = defaultJSON(rawMeta, "{}")
		out.NormalizedLocations = nonNilStrings(out.NormalizedLocations)
		out.EligibleAcademicYears = nonNilInts(out.EligibleAcademicYears)
		out.EligibleGraduationYears = nonNilInts(out.EligibleGraduationYears)
		out.RequiredSkills = nonNilStrings(out.RequiredSkills)
		out.PreferredSkills = nonNilStrings(out.PreferredSkills)

		if err := txDB.QueryRow(ctx, `SELECT name FROM companies WHERE id = $1`, out.CompanyID).Scan(&out.CompanyName); err != nil {
			return mapDBError(err)
		}
		storedJob = &out
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return storedJob, created, nil
}

func (s *jobStore) ListJobs(ctx context.Context, candidateID *uuid.UUID, filter domain.JobFilter) ([]domain.JobWithAssessment, int, error) {
	countSQL, listSQL, args := buildJobListQueries(candidateID, filter)

	var total int
	if err := s.db.QueryRow(ctx, countSQL, args[:len(args)-2]...).Scan(&total); err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := s.db.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	defer rows.Close()

	items := []domain.JobWithAssessment{}
	for rows.Next() {
		item, err := scanJobWithAssessmentRow(rows)
		if err != nil {
			return nil, 0, mapDBError(err)
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapDBError(err)
	}
	return items, total, nil
}

func (s *jobStore) GetJob(ctx context.Context, candidateID *uuid.UUID, id uuid.UUID) (*domain.JobWithAssessment, error) {
	joins, selectCols, args := jobSelectParts(candidateID)
	args = append(args, id)
	wherePos := len(args)

	query := fmt.Sprintf(`
		SELECT %s
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
		%s
		WHERE j.id = $%d
	`, selectCols, joins, wherePos)

	item, err := scanJobWithAssessmentRow(s.db.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, mapDBError(err)
	}
	return item, nil
}

func (s *jobStore) GetJobStats(ctx context.Context, candidateID *uuid.UUID) (*domain.JobStats, error) {
	var stats domain.JobStats
	if candidateID == nil {
		err := s.db.QueryRow(ctx, `
			SELECT
				COUNT(*)::int AS total,
				COUNT(*) FILTER (WHERE created_at >= now() - interval '24 hours')::int AS new_24h
			FROM jobs
		`).Scan(&stats.Total, &stats.New24h)
		if err != nil {
			return nil, mapDBError(err)
		}
		return &stats, nil
	}

	err := s.db.QueryRow(ctx, `
		SELECT
			COUNT(*)::int AS total,
			COUNT(*) FILTER (WHERE j.created_at >= now() - interval '24 hours')::int AS new_24h,
			COUNT(*) FILTER (WHERE a.eligibility_outcome = 'PASS')::int AS eligible,
			COUNT(*) FILTER (WHERE a.priority = 'HIGH')::int AS high_priority,
			COUNT(*) FILTER (WHERE a.eligibility_outcome IN ('NEEDS_REVIEW', 'UNKNOWN'))::int AS needs_review,
			COUNT(*) FILTER (WHERE a.eligibility_outcome = 'FAIL' OR a.priority = 'EXCLUDED')::int AS rejected
		FROM jobs j
		LEFT JOIN job_assessments a ON a.job_id = j.id AND a.candidate_id = $1 AND a.is_current = true
	`, *candidateID).Scan(
		&stats.Total,
		&stats.New24h,
		&stats.Eligible,
		&stats.HighPriority,
		&stats.NeedsReview,
		&stats.Rejected,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &stats, nil
}

func (s *jobStore) MarkRemovedMissingSources(ctx context.Context, companyID uuid.UUID, sourceType string, activeExternalIDs []string) (int, error) {
	if activeExternalIDs == nil {
		activeExternalIDs = []string{}
	}
	var updated int
	err := s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		rows, err := txDB.Query(ctx, `
			UPDATE job_sources
			SET source_status = 'removed',
			    last_checked_at = now(),
			    updated_at = now()
			WHERE company_id = $1
			  AND source_type = $2
			  AND source_status = 'active'
			  AND NOT (external_job_id = ANY($3))
			RETURNING id
		`, companyID, sourceType, activeExternalIDs)
		if err != nil {
			return mapDBError(err)
		}
		removedSourceIDs := []uuid.UUID{}
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return mapDBError(err)
			}
			removedSourceIDs = append(removedSourceIDs, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return mapDBError(err)
		}

		updated = len(removedSourceIDs)
		if len(removedSourceIDs) > 0 {
			if _, err := txDB.Exec(ctx, `
				UPDATE jobs
				SET publication_status = 'removed',
				    updated_at = now()
				WHERE company_id = $1
				  AND primary_source_id = ANY($2)
				  AND publication_status = 'active'
			`, companyID, removedSourceIDs); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return updated, nil
}

func jobSelectParts(candidateID *uuid.UUID) (joins string, selectCols string, args []any) {
	baseJobCols := `
		j.id, j.company_id, c.name, j.primary_source_id, j.dedupe_key, j.title, j.normalized_role_category,
		j.description, j.official_job_url, j.application_url, j.location_raw, j.normalized_locations,
		j.work_mode, j.job_type, j.stipend_amount, j.stipend_currency, j.stipend_period,
		j.eligible_academic_years, j.eligible_graduation_years, j.required_experience_months,
		j.required_skills, j.preferred_skills, j.posting_date, j.deadline,
		j.publication_status, j.verification_status, j.last_verified_at, j.content_hash,
		j.raw_metadata, j.created_at, j.updated_at`

	if candidateID == nil {
		selectCols = baseJobCols + `,
			NULL::uuid, NULL::uuid, NULL::uuid, NULL::text, NULL::text,
			NULL::text, NULL::jsonb, NULL::int, NULL::jsonb, NULL::text,
			NULL::text[], NULL::text[], NULL::text[], NULL::text[], NULL::text[],
			NULL::jsonb, NULL::jsonb, NULL::double precision, NULL::text, NULL::text,
			NULL::boolean, NULL::timestamptz, NULL::timestamptz, NULL::text`
		return "", selectCols, []any{}
	}

	joins = `
		LEFT JOIN job_assessments a ON a.job_id = j.id AND a.candidate_id = $1 AND a.is_current = true
		LEFT JOIN applications app ON app.job_id = j.id AND app.candidate_id = $1`
	selectCols = baseJobCols + `,
		a.id, a.job_id, a.candidate_id, a.assessment_version, a.input_hash,
		a.eligibility_outcome, a.requirement_checks, a.match_score, a.score_breakdown, a.priority,
		a.matched_skills, a.missing_skills, a.candidate_strengths, a.rejection_reasons, a.unknown_conditions,
		a.evidence, a.llm_extraction, a.confidence, a.model_version, a.prompt_version,
		a.is_current, a.created_at, a.updated_at, app.status`
	return joins, selectCols, []any{*candidateID}
}

func buildJobListQueries(candidateID *uuid.UUID, filter domain.JobFilter) (countSQL string, listSQL string, args []any) {
	joins, selectCols, args := jobSelectParts(candidateID)
	argPos := len(args) + 1
	clauses := []string{"1=1"}

	if filter.Location != "" {
		pattern := "%" + filter.Location + "%"
		clauses = append(clauses, fmt.Sprintf("(j.location_raw ILIKE $%d OR EXISTS (SELECT 1 FROM unnest(j.normalized_locations) loc WHERE loc ILIKE $%d))", argPos, argPos))
		args = append(args, pattern)
		argPos++
	}
	if filter.CompanyID != nil {
		clauses = append(clauses, fmt.Sprintf("j.company_id = $%d", argPos))
		args = append(args, *filter.CompanyID)
		argPos++
	}
	if filter.Role != "" {
		pattern := "%" + filter.Role + "%"
		clauses = append(clauses, fmt.Sprintf("(j.normalized_role_category ILIKE $%d OR j.title ILIKE $%d)", argPos, argPos))
		args = append(args, pattern)
		argPos++
	}
	if filter.MinStipend != nil {
		clauses = append(clauses, fmt.Sprintf("j.stipend_amount >= $%d", argPos))
		args = append(args, *filter.MinStipend)
		argPos++
	}
	if filter.WorkMode != nil {
		clauses = append(clauses, fmt.Sprintf("j.work_mode = $%d", argPos))
		args = append(args, string(*filter.WorkMode))
		argPos++
	}
	if filter.PublicationStatus != nil {
		clauses = append(clauses, fmt.Sprintf("j.publication_status = $%d", argPos))
		args = append(args, string(*filter.PublicationStatus))
		argPos++
	}
	if candidateID != nil {
		if filter.MinScore != nil {
			clauses = append(clauses, fmt.Sprintf("a.match_score >= $%d", argPos))
			args = append(args, *filter.MinScore)
			argPos++
		}
		if filter.Eligibility != nil {
			clauses = append(clauses, fmt.Sprintf("a.eligibility_outcome = $%d", argPos))
			args = append(args, string(*filter.Eligibility))
			argPos++
		}
	}
	if filter.Query != "" {
		pattern := "%" + filter.Query + "%"
		clauses = append(clauses, fmt.Sprintf("(j.title ILIKE $%d OR c.name ILIKE $%d OR j.description ILIKE $%d OR COALESCE(j.location_raw, '') ILIKE $%d)", argPos, argPos, argPos, argPos))
		args = append(args, pattern)
		argPos++
	}

	whereSQL := strings.Join(clauses, " AND ")
	orderDir := "DESC"
	if strings.EqualFold(filter.Order, "asc") {
		orderDir = "ASC"
	}

	var orderBySQL string
	switch filter.SortBy {
	case "match_score":
		if candidateID != nil {
			orderBySQL = fmt.Sprintf("a.match_score %s NULLS LAST, j.posting_date DESC NULLS LAST, j.created_at DESC", orderDir)
		} else {
			orderBySQL = fmt.Sprintf("j.posting_date %s NULLS LAST, j.created_at DESC", orderDir)
		}
	case "stipend":
		orderBySQL = fmt.Sprintf("j.stipend_amount %s NULLS LAST, j.posting_date DESC NULLS LAST, j.created_at DESC", orderDir)
	case "posting_date":
		orderBySQL = fmt.Sprintf("j.posting_date %s NULLS LAST, j.created_at %s", orderDir, orderDir)
	default:
		orderBySQL = fmt.Sprintf("j.created_at %s", orderDir)
	}

	limit := clampLimit(filter.Limit, 20, 200)
	offset := clampOffset(filter.Offset)

	countSQL = fmt.Sprintf(`
		SELECT COUNT(*)
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
		%s
		WHERE %s
	`, joins, whereSQL)

	listArgs := make([]any, len(args)+2)
	copy(listArgs, args)
	listArgs[len(args)] = limit
	listArgs[len(args)+1] = offset

	listSQL = fmt.Sprintf(`
		SELECT %s
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
		%s
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, selectCols, joins, whereSQL, orderBySQL, argPos, argPos+1)

	return countSQL, listSQL, listArgs
}

func scanJobWithAssessmentRow(scanner rowScanner) (*domain.JobWithAssessment, error) {
	var (
		j          domain.Job
		rawMeta    []byte
		aID        *uuid.UUID
		aJobID     *uuid.UUID
		aCandID    *uuid.UUID
		aVer       *string
		aInputHash *string
		aOutcome   *string
		aReqChecks []byte
		aScore     *int
		aBreakdown []byte
		aPriority  *string
		aMatched   []string
		aMissing   []string
		aStrengths []string
		aRejects   []string
		aUnknowns  []string
		aEvidence  []byte
		aLLM       []byte
		aConf      *float64
		aModelVer  *string
		aPromptVer *string
		aIsCurrent *bool
		aCreatedAt *time.Time
		aUpdatedAt *time.Time
		appStatus  *string
	)

	err := scanner.Scan(
		&j.ID, &j.CompanyID, &j.CompanyName, &j.PrimarySourceID, &j.DedupeKey, &j.Title, &j.NormalizedRoleCategory,
		&j.Description, &j.OfficialJobURL, &j.ApplicationURL, &j.LocationRaw, &j.NormalizedLocations,
		&j.WorkMode, &j.JobType, &j.StipendAmount, &j.StipendCurrency, &j.StipendPeriod,
		&j.EligibleAcademicYears, &j.EligibleGraduationYears, &j.RequiredExperienceMonths,
		&j.RequiredSkills, &j.PreferredSkills, &j.PostingDate, &j.Deadline,
		&j.PublicationStatus, &j.VerificationStatus, &j.LastVerifiedAt, &j.ContentHash,
		&rawMeta, &j.CreatedAt, &j.UpdatedAt,
		&aID, &aJobID, &aCandID, &aVer, &aInputHash,
		&aOutcome, &aReqChecks, &aScore, &aBreakdown, &aPriority,
		&aMatched, &aMissing, &aStrengths, &aRejects, &aUnknowns,
		&aEvidence, &aLLM, &aConf, &aModelVer, &aPromptVer,
		&aIsCurrent, &aCreatedAt, &aUpdatedAt, &appStatus,
	)
	if err != nil {
		return nil, err
	}

	j.RawMetadata = defaultJSON(rawMeta, "{}")
	j.NormalizedLocations = nonNilStrings(j.NormalizedLocations)
	j.EligibleAcademicYears = nonNilInts(j.EligibleAcademicYears)
	j.EligibleGraduationYears = nonNilInts(j.EligibleGraduationYears)
	j.RequiredSkills = nonNilStrings(j.RequiredSkills)
	j.PreferredSkills = nonNilStrings(j.PreferredSkills)

	out := &domain.JobWithAssessment{
		Job:               j,
		ApplicationStatus: appStatus,
	}

	if aID != nil {
		ass := &domain.JobAssessment{
			ID:                 *aID,
			MatchedSkills:      nonNilStrings(aMatched),
			MissingSkills:      nonNilStrings(aMissing),
			CandidateStrengths: nonNilStrings(aStrengths),
			RejectionReasons:   nonNilStrings(aRejects),
			UnknownConditions:  nonNilStrings(aUnknowns),
			Evidence:           defaultJSON(aEvidence, "[]"),
			LLMExtraction:      defaultJSON(aLLM, "{}"),
			ModelVersion:       aModelVer,
			PromptVersion:      aPromptVer,
			RequirementChecks:  []domain.RequirementCheck{},
		}
		if aJobID != nil {
			ass.JobID = *aJobID
		}
		if aCandID != nil {
			ass.CandidateID = *aCandID
		}
		if aVer != nil {
			ass.AssessmentVersion = *aVer
		}
		if aInputHash != nil {
			ass.InputHash = *aInputHash
		}
		if aOutcome != nil {
			ass.EligibilityOutcome = domain.EligibilityOutcome(*aOutcome)
		}
		if aScore != nil {
			ass.MatchScore = *aScore
		}
		if aPriority != nil {
			ass.Priority = domain.Priority(*aPriority)
		}
		if aConf != nil {
			ass.Confidence = *aConf
		}
		if aIsCurrent != nil {
			ass.IsCurrent = *aIsCurrent
		}
		if aCreatedAt != nil {
			ass.CreatedAt = *aCreatedAt
		}
		if aUpdatedAt != nil {
			ass.UpdatedAt = *aUpdatedAt
		}
		if len(aReqChecks) > 0 {
			if err := json.Unmarshal(aReqChecks, &ass.RequirementChecks); err != nil {
				return nil, fmt.Errorf("unmarshal requirement_checks: %w", err)
			}
			if ass.RequirementChecks == nil {
				ass.RequirementChecks = []domain.RequirementCheck{}
			}
		}
		if len(aBreakdown) > 0 {
			if err := json.Unmarshal(aBreakdown, &ass.ScoreBreakdown); err != nil {
				return nil, fmt.Errorf("unmarshal score_breakdown: %w", err)
			}
		}
		out.Assessment = ass
	}
	return out, nil
}
