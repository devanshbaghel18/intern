package store

import (
	"context"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type resumeStore struct {
	store *PGStore
	db    DBTX
}

var _ domain.ResumeStore = (*resumeStore)(nil)

func (s *resumeStore) ListResumes(ctx context.Context, candidateID uuid.UUID) ([]domain.ResumeVersion, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, candidate_id, name, specialization, version_number, file_name, storage_path,
		       content_type, file_size_bytes, sha256_hash, extracted_text, extracted_metadata,
		       extraction_status, is_default, is_archived, created_at, updated_at
		FROM resume_versions
		WHERE candidate_id = $1 AND is_archived = false
		ORDER BY is_default DESC, version_number DESC, created_at DESC
	`, candidateID)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	resumes := []domain.ResumeVersion{}
	for rows.Next() {
		r, err := scanResumeRow(rows)
		if err != nil {
			return nil, mapDBError(err)
		}
		resumes = append(resumes, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return resumes, nil
}

func (s *resumeStore) GetResume(ctx context.Context, id uuid.UUID) (*domain.ResumeVersion, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, candidate_id, name, specialization, version_number, file_name, storage_path,
		       content_type, file_size_bytes, sha256_hash, extracted_text, extracted_metadata,
		       extraction_status, is_default, is_archived, created_at, updated_at
		FROM resume_versions
		WHERE id = $1
	`, id)
	r, err := scanResumeRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r, nil
}

func (s *resumeStore) CreateResume(ctx context.Context, resume *domain.ResumeVersion) error {
	if resume == nil {
		return fmt.Errorf("%w: resume must not be nil", domain.ErrInvalidInput)
	}
	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		if resume.ID == uuid.Nil {
			resume.ID = uuid.New()
		}
		if resume.ContentType == "" {
			resume.ContentType = "application/pdf"
		}
		if resume.ExtractionStatus == "" {
			resume.ExtractionStatus = "pending"
		}
		resume.ExtractedMetadata = defaultJSON(resume.ExtractedMetadata, "{}")

		if resume.VersionNumber <= 0 {
			var nextVer int
			if err := txDB.QueryRow(ctx, `
				SELECT COALESCE(MAX(version_number), 0) + 1
				FROM resume_versions
				WHERE candidate_id = $1 AND specialization = $2
			`, resume.CandidateID, resume.Specialization).Scan(&nextVer); err != nil {
				return mapDBError(err)
			}
			resume.VersionNumber = nextVer
		}

		if resume.IsDefault && !resume.IsArchived {
			if _, err := txDB.Exec(ctx, `
				UPDATE resume_versions
				SET is_default = false, updated_at = now()
				WHERE candidate_id = $1 AND is_default = true AND is_archived = false
			`, resume.CandidateID); err != nil {
				return mapDBError(err)
			}
		}

		if err := txDB.QueryRow(ctx, `
			INSERT INTO resume_versions (
				id, candidate_id, name, specialization, version_number, file_name, storage_path,
				content_type, file_size_bytes, sha256_hash, extracted_text, extracted_metadata,
				extraction_status, is_default, is_archived
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7,
				$8, $9, $10, $11, $12,
				$13, $14, $15
			)
			RETURNING created_at, updated_at
		`,
			resume.ID, resume.CandidateID, resume.Name, resume.Specialization, resume.VersionNumber,
			resume.FileName, resume.StoragePath, resume.ContentType, resume.FileSizeBytes,
			resume.SHA256Hash, resume.ExtractedText, resume.ExtractedMetadata,
			resume.ExtractionStatus, resume.IsDefault, resume.IsArchived,
		).Scan(&resume.CreatedAt, &resume.UpdatedAt); err != nil {
			return mapDBError(err)
		}

		if resume.IsDefault && !resume.IsArchived {
			if _, err := txDB.Exec(ctx, `
				UPDATE candidate_profiles
				SET default_resume_id = $1, updated_at = now()
				WHERE id = $2
			`, resume.ID, resume.CandidateID); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
}

func (s *resumeStore) UpdateResume(ctx context.Context, resume *domain.ResumeVersion) error {
	if resume == nil {
		return fmt.Errorf("%w: resume must not be nil", domain.ErrInvalidInput)
	}
	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		resume.ExtractedMetadata = defaultJSON(resume.ExtractedMetadata, "{}")

		if resume.IsDefault && !resume.IsArchived {
			if _, err := txDB.Exec(ctx, `
				UPDATE resume_versions
				SET is_default = false, updated_at = now()
				WHERE candidate_id = $1 AND id <> $2 AND is_default = true AND is_archived = false
			`, resume.CandidateID, resume.ID); err != nil {
				return mapDBError(err)
			}
		}

		err := txDB.QueryRow(ctx, `
			UPDATE resume_versions
			SET name = $3,
			    specialization = $4,
			    extracted_text = $5,
			    extracted_metadata = $6,
			    extraction_status = $7,
			    is_default = $8,
			    is_archived = $9,
			    updated_at = now()
			WHERE id = $1 AND candidate_id = $2
			RETURNING updated_at
		`,
			resume.ID, resume.CandidateID, resume.Name, resume.Specialization,
			resume.ExtractedText, resume.ExtractedMetadata, resume.ExtractionStatus,
			resume.IsDefault, resume.IsArchived,
		).Scan(&resume.UpdatedAt)
		if err != nil {
			return mapDBError(err)
		}

		if resume.IsDefault && !resume.IsArchived {
			if _, err := txDB.Exec(ctx, `
				UPDATE candidate_profiles
				SET default_resume_id = $1, updated_at = now()
				WHERE id = $2
			`, resume.ID, resume.CandidateID); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
}

func (s *resumeStore) SetDefaultResume(ctx context.Context, candidateID, resumeID uuid.UUID) error {
	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		var isArchived bool
		err := txDB.QueryRow(ctx, `
			SELECT is_archived
			FROM resume_versions
			WHERE id = $1 AND candidate_id = $2
			FOR UPDATE
		`, resumeID, candidateID).Scan(&isArchived)
		if err != nil {
			return mapDBError(err)
		}
		if isArchived {
			return fmt.Errorf("%w: cannot set archived resume as default", domain.ErrConflict)
		}

		if _, err := txDB.Exec(ctx, `
			UPDATE resume_versions
			SET is_default = false, updated_at = now()
			WHERE candidate_id = $1 AND id <> $2 AND is_default = true AND is_archived = false
		`, candidateID, resumeID); err != nil {
			return mapDBError(err)
		}

		if _, err := txDB.Exec(ctx, `
			UPDATE resume_versions
			SET is_default = true, updated_at = now()
			WHERE id = $1 AND candidate_id = $2
		`, resumeID, candidateID); err != nil {
			return mapDBError(err)
		}

		if _, err := txDB.Exec(ctx, `
			UPDATE candidate_profiles
			SET default_resume_id = $1, updated_at = now()
			WHERE id = $2
		`, resumeID, candidateID); err != nil {
			return mapDBError(err)
		}
		return nil
	})
}

func (s *resumeStore) ArchiveResume(ctx context.Context, candidateID, resumeID uuid.UUID) error {
	return s.store.WithTx(ctx, func(txStore domain.Store) error {
		txDB := txStore.(*PGStore).db
		tag, err := txDB.Exec(ctx, `
			UPDATE resume_versions
			SET is_archived = true, is_default = false, updated_at = now()
			WHERE id = $1 AND candidate_id = $2
		`, resumeID, candidateID)
		if err != nil {
			return mapDBError(err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}

		if _, err := txDB.Exec(ctx, `
			UPDATE candidate_profiles
			SET default_resume_id = NULL, updated_at = now()
			WHERE id = $1 AND default_resume_id = $2
		`, candidateID, resumeID); err != nil {
			return mapDBError(err)
		}
		return nil
	})
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanResumeRow(scanner rowScanner) (*domain.ResumeVersion, error) {
	var r domain.ResumeVersion
	var metaRaw []byte
	err := scanner.Scan(
		&r.ID, &r.CandidateID, &r.Name, &r.Specialization, &r.VersionNumber,
		&r.FileName, &r.StoragePath, &r.ContentType, &r.FileSizeBytes, &r.SHA256Hash,
		&r.ExtractedText, &metaRaw, &r.ExtractionStatus, &r.IsDefault, &r.IsArchived,
		&r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	r.ExtractedMetadata = defaultJSON(metaRaw, "{}")
	return &r, nil
}
