package store

import (
	"context"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type companyStore struct {
	db DBTX
}

var _ domain.CompanyStore = (*companyStore)(nil)

func (s *companyStore) ListCompanies(ctx context.Context) ([]domain.Company, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, name, slug, website_url, careers_url, ats_type, board_identifier,
		       company_tier, enabled, scan_interval_minutes, last_scanned_at, next_scan_at,
		       last_error, consecutive_failures, metadata, created_at, updated_at
		FROM companies
		ORDER BY name ASC, created_at ASC
	`)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	companies := []domain.Company{}
	for rows.Next() {
		c, err := scanCompanyRow(rows)
		if err != nil {
			return nil, mapDBError(err)
		}
		companies = append(companies, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return companies, nil
}

func (s *companyStore) ListEnabledDueForScan(ctx context.Context) ([]domain.Company, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, name, slug, website_url, careers_url, ats_type, board_identifier,
		       company_tier, enabled, scan_interval_minutes, last_scanned_at, next_scan_at,
		       last_error, consecutive_failures, metadata, created_at, updated_at
		FROM companies
		WHERE enabled = true AND (next_scan_at IS NULL OR next_scan_at <= now())
		ORDER BY next_scan_at ASC NULLS FIRST, created_at ASC
	`)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	companies := []domain.Company{}
	for rows.Next() {
		c, err := scanCompanyRow(rows)
		if err != nil {
			return nil, mapDBError(err)
		}
		companies = append(companies, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return companies, nil
}

func (s *companyStore) GetCompany(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, name, slug, website_url, careers_url, ats_type, board_identifier,
		       company_tier, enabled, scan_interval_minutes, last_scanned_at, next_scan_at,
		       last_error, consecutive_failures, metadata, created_at, updated_at
		FROM companies
		WHERE id = $1
	`, id)
	c, err := scanCompanyRow(row)
	if err != nil {
		return nil, mapDBError(err)
	}
	return c, nil
}

func (s *companyStore) CreateCompany(ctx context.Context, company *domain.Company) error {
	if company == nil {
		return fmt.Errorf("%w: company must not be nil", domain.ErrInvalidInput)
	}
	if company.ID == uuid.Nil {
		company.ID = uuid.New()
	}
	if company.CompanyTier == "" {
		company.CompanyTier = domain.CompanyTierCredibleStartup
	}
	if company.ScanIntervalMinutes <= 0 {
		company.ScanIntervalMinutes = 360
	}
	company.Metadata = defaultJSON(company.Metadata, "{}")

	err := s.db.QueryRow(ctx, `
		INSERT INTO companies (
			id, name, slug, website_url, careers_url, ats_type, board_identifier,
			company_tier, enabled, scan_interval_minutes, last_scanned_at, next_scan_at,
			last_error, consecutive_failures, metadata
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15
		)
		RETURNING created_at, updated_at
	`,
		company.ID, company.Name, company.Slug, company.WebsiteURL, company.CareersURL,
		company.ATSType, company.BoardIdentifier, company.CompanyTier, company.Enabled,
		company.ScanIntervalMinutes, company.LastScannedAt, company.NextScanAt,
		company.LastError, company.ConsecutiveFailures, company.Metadata,
	).Scan(&company.CreatedAt, &company.UpdatedAt)
	return mapDBError(err)
}

func (s *companyStore) UpdateCompany(ctx context.Context, company *domain.Company) error {
	if company == nil {
		return fmt.Errorf("%w: company must not be nil", domain.ErrInvalidInput)
	}
	company.Metadata = defaultJSON(company.Metadata, "{}")

	err := s.db.QueryRow(ctx, `
		UPDATE companies
		SET name = $2,
		    slug = $3,
		    website_url = $4,
		    careers_url = $5,
		    ats_type = $6,
		    board_identifier = $7,
		    company_tier = $8,
		    enabled = $9,
		    scan_interval_minutes = $10,
		    next_scan_at = $11,
		    metadata = $12,
		    updated_at = now()
		WHERE id = $1
		RETURNING updated_at
	`,
		company.ID, company.Name, company.Slug, company.WebsiteURL, company.CareersURL,
		company.ATSType, company.BoardIdentifier, company.CompanyTier, company.Enabled,
		company.ScanIntervalMinutes, company.NextScanAt, company.Metadata,
	).Scan(&company.UpdatedAt)
	return mapDBError(err)
}

func (s *companyStore) DeleteCompany(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM companies WHERE id = $1`, id)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *companyStore) RecordScanResult(ctx context.Context, id uuid.UUID, scanErr *string) error {
	var (
		tag interface{ RowsAffected() int64 }
		err error
	)
	if scanErr == nil {
		tag, err = s.db.Exec(ctx, `
			UPDATE companies
			SET last_scanned_at = now(),
			    next_scan_at = now() + (scan_interval_minutes * interval '1 minute'),
			    last_error = NULL,
			    consecutive_failures = 0,
			    updated_at = now()
			WHERE id = $1
		`, id)
	} else {
		tag, err = s.db.Exec(ctx, `
			UPDATE companies
			SET last_scanned_at = now(),
			    next_scan_at = now() + (scan_interval_minutes * interval '1 minute'),
			    last_error = $2,
			    consecutive_failures = consecutive_failures + 1,
			    updated_at = now()
			WHERE id = $1
		`, id, *scanErr)
	}
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanCompanyRow(scanner rowScanner) (*domain.Company, error) {
	var c domain.Company
	var metaRaw []byte
	err := scanner.Scan(
		&c.ID, &c.Name, &c.Slug, &c.WebsiteURL, &c.CareersURL,
		&c.ATSType, &c.BoardIdentifier, &c.CompanyTier, &c.Enabled,
		&c.ScanIntervalMinutes, &c.LastScannedAt, &c.NextScanAt,
		&c.LastError, &c.ConsecutiveFailures, &metaRaw, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.Metadata = defaultJSON(metaRaw, "{}")
	return &c, nil
}
