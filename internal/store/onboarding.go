package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type onboardingStore struct {
	db DBTX
}

var _ domain.OnboardingStore = (*onboardingStore)(nil)

func (s *onboardingStore) CreateResumeDocument(ctx context.Context, doc *domain.ResumeDocument) error {
	if doc == nil {
		return fmt.Errorf("%w: resume document must not be nil", domain.ErrInvalidInput)
	}
	if doc.ID == uuid.Nil {
		doc.ID = uuid.New()
	}
	if doc.ParsingStatus == "" {
		doc.ParsingStatus = domain.ParsingPending
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO resume_documents (
			id, tenant_id, candidate_id, object_key, original_filename,
			mime_type, file_size_bytes, sha256_hash, parsing_status, parsing_error
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING created_at, updated_at
	`, doc.ID, doc.TenantID, doc.CandidateID, doc.ObjectKey, doc.OriginalFilename,
		doc.MimeType, doc.FileSizeBytes, doc.SHA256Hash, doc.ParsingStatus, doc.ParsingError,
	).Scan(&doc.CreatedAt, &doc.UpdatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) GetResumeDocument(ctx context.Context, tenantID, docID uuid.UUID) (*domain.ResumeDocument, error) {
	var d domain.ResumeDocument
	err := s.db.QueryRow(ctx, `
		SELECT id, tenant_id, candidate_id, object_key, original_filename,
		       mime_type, file_size_bytes, sha256_hash, parsing_status, parsing_error,
		       created_at, updated_at
		FROM resume_documents
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, docID).Scan(
		&d.ID, &d.TenantID, &d.CandidateID, &d.ObjectKey, &d.OriginalFilename,
		&d.MimeType, &d.FileSizeBytes, &d.SHA256Hash, &d.ParsingStatus, &d.ParsingError,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &d, nil
}

func (s *onboardingStore) UpdateResumeDocumentStatus(ctx context.Context, tenantID, docID uuid.UUID, status domain.ParsingStatus, parsingErr *string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE resume_documents
		SET parsing_status = $3, parsing_error = $4, updated_at = now()
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, docID, status, parsingErr)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) ListResumeDocuments(ctx context.Context, tenantID, candidateID uuid.UUID) ([]domain.ResumeDocument, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, tenant_id, candidate_id, object_key, original_filename,
		       mime_type, file_size_bytes, sha256_hash, parsing_status, parsing_error,
		       created_at, updated_at
		FROM resume_documents
		WHERE tenant_id = $1 AND candidate_id = $2
		ORDER BY created_at DESC
	`, tenantID, candidateID)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	var out []domain.ResumeDocument
	for rows.Next() {
		var d domain.ResumeDocument
		if err := rows.Scan(
			&d.ID, &d.TenantID, &d.CandidateID, &d.ObjectKey, &d.OriginalFilename,
			&d.MimeType, &d.FileSizeBytes, &d.SHA256Hash, &d.ParsingStatus, &d.ParsingError,
			&d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		out = append(out, d)
	}
	return out, mapDBError(rows.Err())
}

func (s *onboardingStore) CreateResumeExtraction(ctx context.Context, ext *domain.ResumeExtraction) error {
	if ext == nil {
		return fmt.Errorf("%w: extraction must not be nil", domain.ErrInvalidInput)
	}
	if ext.ID == uuid.Nil {
		ext.ID = uuid.New()
	}
	if ext.Status == "" {
		ext.Status = domain.ExtractionPendingConfirmation
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO resume_extractions (
			id, tenant_id, resume_document_id, model_version, prompt_version,
			raw_structured_json, uncertainties, status, confirmed_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING created_at
	`, ext.ID, ext.TenantID, ext.ResumeDocumentID, ext.ModelVersion, ext.PromptVersion,
		defaultJSON(ext.RawStructuredJSON, `{}`), defaultJSON(ext.Uncertainties, `[]`),
		ext.Status, ext.ConfirmedAt,
	).Scan(&ext.CreatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) GetLatestResumeExtraction(ctx context.Context, tenantID, docID uuid.UUID) (*domain.ResumeExtraction, error) {
	var e domain.ResumeExtraction
	err := s.db.QueryRow(ctx, `
		SELECT id, tenant_id, resume_document_id, model_version, prompt_version,
		       raw_structured_json, uncertainties, status, confirmed_at, created_at
		FROM resume_extractions
		WHERE tenant_id = $1 AND resume_document_id = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, tenantID, docID).Scan(
		&e.ID, &e.TenantID, &e.ResumeDocumentID, &e.ModelVersion, &e.PromptVersion,
		&e.RawStructuredJSON, &e.Uncertainties, &e.Status, &e.ConfirmedAt, &e.CreatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &e, nil
}

func (s *onboardingStore) GetLatestCandidateExtraction(ctx context.Context, tenantID, candidateID uuid.UUID) (*domain.ResumeExtraction, error) {
	var e domain.ResumeExtraction
	err := s.db.QueryRow(ctx, `
		SELECT re.id, re.tenant_id, re.resume_document_id, re.model_version, re.prompt_version,
		       re.raw_structured_json, re.uncertainties, re.status, re.confirmed_at, re.created_at
		FROM resume_extractions re
		JOIN resume_documents rd ON rd.id = re.resume_document_id
		WHERE re.tenant_id = $1 AND rd.candidate_id = $2
		ORDER BY re.created_at DESC
		LIMIT 1
	`, tenantID, candidateID).Scan(
		&e.ID, &e.TenantID, &e.ResumeDocumentID, &e.ModelVersion, &e.PromptVersion,
		&e.RawStructuredJSON, &e.Uncertainties, &e.Status, &e.ConfirmedAt, &e.CreatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}
	return &e, nil
}

func (s *onboardingStore) ConfirmResumeExtraction(ctx context.Context, tenantID, extID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE resume_extractions
		SET status = 'CONFIRMED', confirmed_at = COALESCE(confirmed_at, now())
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, extID)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) ListSkills(ctx context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateSkill, error) {
	query := `
		SELECT id, tenant_id, candidate_id, skill_name, category, evidence, source_section,
		       evidence_type, proficiency, confidence, verification_status, resume_document_id,
		       created_at, updated_at
		FROM candidate_skills
		WHERE tenant_id = $1 AND candidate_id = $2
	`
	args := []any{tenantID, candidateID}
	if status != nil {
		query += ` AND verification_status = $3`
		args = append(args, *status)
	}
	query += ` ORDER BY confidence DESC, skill_name ASC`

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	var out []domain.CandidateSkill
	for rows.Next() {
		var sk domain.CandidateSkill
		if err := rows.Scan(
			&sk.ID, &sk.TenantID, &sk.CandidateID, &sk.SkillName, &sk.Category, &sk.Evidence,
			&sk.SourceSection, &sk.EvidenceType, &sk.Proficiency, &sk.Confidence,
			&sk.VerificationStatus, &sk.ResumeDocumentID, &sk.CreatedAt, &sk.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		out = append(out, sk)
	}
	return out, mapDBError(rows.Err())
}

func (s *onboardingStore) UpsertSkill(ctx context.Context, skill *domain.CandidateSkill) error {
	if skill == nil {
		return fmt.Errorf("%w: skill must not be nil", domain.ErrInvalidInput)
	}
	if skill.ID == uuid.Nil {
		skill.ID = uuid.New()
	}
	if skill.EvidenceType == "" {
		skill.EvidenceType = domain.EvidenceExplicitMention
	}
	if skill.Proficiency == "" {
		skill.Proficiency = "FAMILIAR"
	}
	if skill.VerificationStatus == "" {
		skill.VerificationStatus = domain.VerificationPendingConfirmation
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_skills (
			id, tenant_id, candidate_id, skill_name, category, evidence, source_section,
			evidence_type, proficiency, confidence, verification_status, resume_document_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			skill_name = EXCLUDED.skill_name,
			category = EXCLUDED.category,
			evidence = EXCLUDED.evidence,
			source_section = EXCLUDED.source_section,
			evidence_type = EXCLUDED.evidence_type,
			proficiency = EXCLUDED.proficiency,
			confidence = EXCLUDED.confidence,
			verification_status = EXCLUDED.verification_status,
			updated_at = now()
		WHERE candidate_skills.tenant_id = EXCLUDED.tenant_id
		RETURNING created_at, updated_at
	`, skill.ID, skill.TenantID, skill.CandidateID, skill.SkillName, skill.Category, skill.Evidence,
		skill.SourceSection, skill.EvidenceType, skill.Proficiency, skill.Confidence,
		skill.VerificationStatus, skill.ResumeDocumentID,
	).Scan(&skill.CreatedAt, &skill.UpdatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) UpdateSkillStatus(ctx context.Context, tenantID, candidateID, skillID uuid.UUID, status domain.SkillVerificationStatus) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE candidate_skills
		SET verification_status = $4, updated_at = now()
		WHERE tenant_id = $1 AND candidate_id = $2 AND id = $3
	`, tenantID, candidateID, skillID, status)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) DeleteSkill(ctx context.Context, tenantID, candidateID, skillID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM candidate_skills
		WHERE tenant_id = $1 AND candidate_id = $2 AND id = $3
	`, tenantID, candidateID, skillID)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) ListProjects(ctx context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateProject, error) {
	query := `
		SELECT id, tenant_id, candidate_id, name, description, tech_stack, url,
		       verification_status, resume_document_id, created_at, updated_at
		FROM candidate_projects
		WHERE tenant_id = $1 AND candidate_id = $2
	`
	args := []any{tenantID, candidateID}
	if status != nil {
		query += ` AND verification_status = $3`
		args = append(args, *status)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	var out []domain.CandidateProject
	for rows.Next() {
		var p domain.CandidateProject
		var stackRaw json.RawMessage
		if err := rows.Scan(
			&p.ID, &p.TenantID, &p.CandidateID, &p.Name, &p.Description, &stackRaw, &p.URL,
			&p.VerificationStatus, &p.ResumeDocumentID, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		_ = json.Unmarshal(stackRaw, &p.TechStack)
		if p.TechStack == nil {
			p.TechStack = []string{}
		}
		out = append(out, p)
	}
	return out, mapDBError(rows.Err())
}

func (s *onboardingStore) CreateProject(ctx context.Context, proj *domain.CandidateProject) error {
	if proj == nil {
		return fmt.Errorf("%w: project must not be nil", domain.ErrInvalidInput)
	}
	if proj.ID == uuid.Nil {
		proj.ID = uuid.New()
	}
	if proj.VerificationStatus == "" {
		proj.VerificationStatus = domain.VerificationPendingConfirmation
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_projects (
			id, tenant_id, candidate_id, name, description, tech_stack, url,
			verification_status, resume_document_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING created_at, updated_at
	`, proj.ID, proj.TenantID, proj.CandidateID, proj.Name, proj.Description,
		marshalStringSlice(proj.TechStack), proj.URL, proj.VerificationStatus, proj.ResumeDocumentID,
	).Scan(&proj.CreatedAt, &proj.UpdatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) UpdateProjectStatus(ctx context.Context, tenantID, candidateID, projID uuid.UUID, status domain.SkillVerificationStatus) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE candidate_projects
		SET verification_status = $4, updated_at = now()
		WHERE tenant_id = $1 AND candidate_id = $2 AND id = $3
	`, tenantID, candidateID, projID, status)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) ListEducation(ctx context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateEducation, error) {
	query := `
		SELECT id, tenant_id, candidate_id, institution, degree, field_of_study,
		       start_year, end_year, gpa, verification_status, resume_document_id,
		       created_at, updated_at
		FROM candidate_education
		WHERE tenant_id = $1 AND candidate_id = $2
	`
	args := []any{tenantID, candidateID}
	if status != nil {
		query += ` AND verification_status = $3`
		args = append(args, *status)
	}
	query += ` ORDER BY COALESCE(end_year, 9999) DESC, created_at DESC`

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	var out []domain.CandidateEducation
	for rows.Next() {
		var e domain.CandidateEducation
		if err := rows.Scan(
			&e.ID, &e.TenantID, &e.CandidateID, &e.Institution, &e.Degree, &e.FieldOfStudy,
			&e.StartYear, &e.EndYear, &e.GPA, &e.VerificationStatus, &e.ResumeDocumentID,
			&e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		out = append(out, e)
	}
	return out, mapDBError(rows.Err())
}

func (s *onboardingStore) CreateEducation(ctx context.Context, edu *domain.CandidateEducation) error {
	if edu == nil {
		return fmt.Errorf("%w: education must not be nil", domain.ErrInvalidInput)
	}
	if edu.ID == uuid.Nil {
		edu.ID = uuid.New()
	}
	if edu.VerificationStatus == "" {
		edu.VerificationStatus = domain.VerificationPendingConfirmation
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_education (
			id, tenant_id, candidate_id, institution, degree, field_of_study,
			start_year, end_year, gpa, verification_status, resume_document_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING created_at, updated_at
	`, edu.ID, edu.TenantID, edu.CandidateID, edu.Institution, edu.Degree, edu.FieldOfStudy,
		edu.StartYear, edu.EndYear, edu.GPA, edu.VerificationStatus, edu.ResumeDocumentID,
	).Scan(&edu.CreatedAt, &edu.UpdatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) UpdateEducationStatus(ctx context.Context, tenantID, candidateID, eduID uuid.UUID, status domain.SkillVerificationStatus) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE candidate_education
		SET verification_status = $4, updated_at = now()
		WHERE tenant_id = $1 AND candidate_id = $2 AND id = $3
	`, tenantID, candidateID, eduID, status)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *onboardingStore) ListExperience(ctx context.Context, tenantID, candidateID uuid.UUID, status *domain.SkillVerificationStatus) ([]domain.CandidateExperience, error) {
	query := `
		SELECT id, tenant_id, candidate_id, company, role, start_date, end_date,
		       highlights, verification_status, resume_document_id, created_at, updated_at
		FROM candidate_experience
		WHERE tenant_id = $1 AND candidate_id = $2
	`
	args := []any{tenantID, candidateID}
	if status != nil {
		query += ` AND verification_status = $3`
		args = append(args, *status)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	var out []domain.CandidateExperience
	for rows.Next() {
		var ex domain.CandidateExperience
		var hiRaw json.RawMessage
		if err := rows.Scan(
			&ex.ID, &ex.TenantID, &ex.CandidateID, &ex.Company, &ex.Role, &ex.StartDate, &ex.EndDate,
			&hiRaw, &ex.VerificationStatus, &ex.ResumeDocumentID, &ex.CreatedAt, &ex.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		_ = json.Unmarshal(hiRaw, &ex.Highlights)
		if ex.Highlights == nil {
			ex.Highlights = []string{}
		}
		out = append(out, ex)
	}
	return out, mapDBError(rows.Err())
}

func (s *onboardingStore) CreateExperience(ctx context.Context, exp *domain.CandidateExperience) error {
	if exp == nil {
		return fmt.Errorf("%w: experience must not be nil", domain.ErrInvalidInput)
	}
	if exp.ID == uuid.Nil {
		exp.ID = uuid.New()
	}
	if exp.VerificationStatus == "" {
		exp.VerificationStatus = domain.VerificationPendingConfirmation
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_experience (
			id, tenant_id, candidate_id, company, role, start_date, end_date,
			highlights, verification_status, resume_document_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING created_at, updated_at
	`, exp.ID, exp.TenantID, exp.CandidateID, exp.Company, exp.Role, exp.StartDate, exp.EndDate,
		marshalStringSlice(exp.Highlights), exp.VerificationStatus, exp.ResumeDocumentID,
	).Scan(&exp.CreatedAt, &exp.UpdatedAt)
	return mapDBError(err)
}

func (s *onboardingStore) UpdateExperienceStatus(ctx context.Context, tenantID, candidateID, expID uuid.UUID, status domain.SkillVerificationStatus) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE candidate_experience
		SET verification_status = $4, updated_at = now()
		WHERE tenant_id = $1 AND candidate_id = $2 AND id = $3
	`, tenantID, candidateID, expID, status)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
