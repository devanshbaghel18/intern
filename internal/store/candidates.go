package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type candidateStore struct {
	db DBTX
}

var _ domain.CandidateStore = (*candidateStore)(nil)

func (s *candidateStore) GetPrimaryProfile(ctx context.Context) (*domain.CandidateProfile, error) {
	var p domain.CandidateProfile
	var userID *uuid.UUID
	var err error
	if tid, ok := domain.TenantFromContext(ctx); ok {
		err = s.db.QueryRow(ctx, `
			SELECT id, tenant_id, user_id, full_name, email, phone, location, university, degree, major,
			       current_academic_year, expected_graduation_year, graduation_date,
			       linkedin_url, github_url, portfolio_url, summary,
			       skills, technical_interests, default_resume_id, confirmed_at, created_at, updated_at
			FROM candidate_profiles
			WHERE tenant_id = $1
			ORDER BY created_at ASC
			LIMIT 1
		`, tid).Scan(
			&p.ID, &p.TenantID, &userID, &p.FullName, &p.Email, &p.Phone, &p.Location, &p.University, &p.Degree, &p.Major,
			&p.CurrentAcademicYear, &p.ExpectedGraduationYear, &p.GraduationDate,
			&p.LinkedInURL, &p.GitHubURL, &p.PortfolioURL, &p.Summary,
			&p.Skills, &p.TechnicalInterests, &p.DefaultResumeID, &p.ConfirmedAt, &p.CreatedAt, &p.UpdatedAt,
		)
	} else {
		err = s.db.QueryRow(ctx, `
			SELECT id, user_id, full_name, email, phone, location, university, degree, major,
			       current_academic_year, expected_graduation_year, graduation_date,
			       linkedin_url, github_url, portfolio_url, summary,
			       skills, technical_interests, default_resume_id, created_at, updated_at
			FROM candidate_profiles
			ORDER BY created_at ASC
			LIMIT 1
		`).Scan(
			&p.ID, &userID, &p.FullName, &p.Email, &p.Phone, &p.Location, &p.University, &p.Degree, &p.Major,
			&p.CurrentAcademicYear, &p.ExpectedGraduationYear, &p.GraduationDate,
			&p.LinkedInURL, &p.GitHubURL, &p.PortfolioURL, &p.Summary,
			&p.Skills, &p.TechnicalInterests, &p.DefaultResumeID, &p.CreatedAt, &p.UpdatedAt,
		)
	}
	if err != nil {
		return nil, mapDBError(err)
	}
	if userID != nil {
		p.UserID = *userID
	}
	p.Skills = nonNilStrings(p.Skills)
	p.TechnicalInterests = nonNilStrings(p.TechnicalInterests)
	return &p, nil
}

func (s *candidateStore) UpsertProfile(ctx context.Context, profile *domain.CandidateProfile) error {
	if profile == nil {
		return fmt.Errorf("%w: profile must not be nil", domain.ErrInvalidInput)
	}
	if profile.UserID == uuid.Nil {
		return fmt.Errorf("%w: user_id is required", domain.ErrInvalidInput)
	}
	if profile.ID == uuid.Nil {
		profile.ID = uuid.New()
	}
	if profile.TenantID == uuid.Nil {
		if tid, ok := domain.TenantFromContext(ctx); ok {
			profile.TenantID = tid
		}
	}
	profile.Skills = nonNilStrings(profile.Skills)
	profile.TechnicalInterests = nonNilStrings(profile.TechnicalInterests)

	if profile.TenantID != uuid.Nil {
		err := s.db.QueryRow(ctx, `
			INSERT INTO candidate_profiles (
				id, tenant_id, user_id, full_name, email, phone, location, university, degree, major,
				current_academic_year, expected_graduation_year, graduation_date,
				linkedin_url, github_url, portfolio_url, summary,
				skills, technical_interests, default_resume_id, confirmed_at
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
				$11, $12, $13,
				$14, $15, $16, $17,
				$18, $19, $20, $21
			)
			ON CONFLICT (user_id) DO UPDATE SET
				full_name = EXCLUDED.full_name,
				email = EXCLUDED.email,
				phone = EXCLUDED.phone,
				location = EXCLUDED.location,
				university = EXCLUDED.university,
				degree = EXCLUDED.degree,
				major = EXCLUDED.major,
				current_academic_year = EXCLUDED.current_academic_year,
				expected_graduation_year = EXCLUDED.expected_graduation_year,
				graduation_date = EXCLUDED.graduation_date,
				linkedin_url = EXCLUDED.linkedin_url,
				github_url = EXCLUDED.github_url,
				portfolio_url = EXCLUDED.portfolio_url,
				summary = EXCLUDED.summary,
				skills = EXCLUDED.skills,
				technical_interests = EXCLUDED.technical_interests,
				default_resume_id = COALESCE(EXCLUDED.default_resume_id, candidate_profiles.default_resume_id),
				confirmed_at = COALESCE(EXCLUDED.confirmed_at, candidate_profiles.confirmed_at),
				updated_at = now()
			RETURNING id, default_resume_id, confirmed_at, created_at, updated_at
		`,
			profile.ID, profile.TenantID, profile.UserID, profile.FullName, profile.Email, profile.Phone,
			profile.Location, profile.University, profile.Degree, profile.Major,
			profile.CurrentAcademicYear, profile.ExpectedGraduationYear, profile.GraduationDate,
			profile.LinkedInURL, profile.GitHubURL, profile.PortfolioURL, profile.Summary,
			profile.Skills, profile.TechnicalInterests, profile.DefaultResumeID, profile.ConfirmedAt,
		).Scan(&profile.ID, &profile.DefaultResumeID, &profile.ConfirmedAt, &profile.CreatedAt, &profile.UpdatedAt)
		return mapDBError(err)
	}

	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_profiles (
			id, user_id, full_name, email, phone, location, university, degree, major,
			current_academic_year, expected_graduation_year, graduation_date,
			linkedin_url, github_url, portfolio_url, summary,
			skills, technical_interests, default_resume_id
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			$10, $11, $12,
			$13, $14, $15, $16,
			$17, $18, $19
		)
		ON CONFLICT (user_id) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			email = EXCLUDED.email,
			phone = EXCLUDED.phone,
			location = EXCLUDED.location,
			university = EXCLUDED.university,
			degree = EXCLUDED.degree,
			major = EXCLUDED.major,
			current_academic_year = EXCLUDED.current_academic_year,
			expected_graduation_year = EXCLUDED.expected_graduation_year,
			graduation_date = EXCLUDED.graduation_date,
			linkedin_url = EXCLUDED.linkedin_url,
			github_url = EXCLUDED.github_url,
			portfolio_url = EXCLUDED.portfolio_url,
			summary = EXCLUDED.summary,
			skills = EXCLUDED.skills,
			technical_interests = EXCLUDED.technical_interests,
			default_resume_id = COALESCE(EXCLUDED.default_resume_id, candidate_profiles.default_resume_id),
			updated_at = now()
		RETURNING id, default_resume_id, created_at, updated_at
	`,
		profile.ID, profile.UserID, profile.FullName, profile.Email, profile.Phone,
		profile.Location, profile.University, profile.Degree, profile.Major,
		profile.CurrentAcademicYear, profile.ExpectedGraduationYear, profile.GraduationDate,
		profile.LinkedInURL, profile.GitHubURL, profile.PortfolioURL, profile.Summary,
		profile.Skills, profile.TechnicalInterests, profile.DefaultResumeID,
	).Scan(&profile.ID, &profile.DefaultResumeID, &profile.CreatedAt, &profile.UpdatedAt)
	return mapDBError(err)
}

func (s *candidateStore) GetPreferences(ctx context.Context, candidateID uuid.UUID) (*domain.Preferences, error) {
	var prefs domain.Preferences
	var ratesRaw []byte
	var workModesRaw, companyTiersRaw []string

	err := s.db.QueryRow(ctx, `
		SELECT id, candidate_id, min_stipend_monthly, stipend_currency,
		       allow_undisclosed_stipend, allow_unpaid, currency_conversion_rates,
		       preferred_cities, allowed_work_modes, preferred_roles, preferred_company_tiers,
		       accepted_graduation_years, current_academic_year, min_relevance_score,
		       max_daily_applications, application_mode, discovery_paused, applications_paused,
		       created_at, updated_at
		FROM preferences
		WHERE candidate_id = $1
	`, candidateID).Scan(
		&prefs.ID, &prefs.CandidateID, &prefs.MinStipendMonthly, &prefs.StipendCurrency,
		&prefs.AllowUndisclosedStipend, &prefs.AllowUnpaid, &ratesRaw,
		&prefs.PreferredCities, &workModesRaw, &prefs.PreferredRoles, &companyTiersRaw,
		&prefs.AcceptedGraduationYears, &prefs.CurrentAcademicYear, &prefs.MinRelevanceScore,
		&prefs.MaxDailyApplications, &prefs.ApplicationMode, &prefs.DiscoveryPaused, &prefs.ApplicationsPaused,
		&prefs.CreatedAt, &prefs.UpdatedAt,
	)
	if err != nil {
		return nil, mapDBError(err)
	}

	prefs.CurrencyConversionRates = make(map[string]float64)
	if len(ratesRaw) > 0 {
		if err := json.Unmarshal(ratesRaw, &prefs.CurrencyConversionRates); err != nil {
			return nil, fmt.Errorf("unmarshal currency_conversion_rates: %w", err)
		}
		if prefs.CurrencyConversionRates == nil {
			prefs.CurrencyConversionRates = make(map[string]float64)
		}
	}
	prefs.PreferredCities = nonNilStrings(prefs.PreferredCities)
	prefs.PreferredRoles = nonNilStrings(prefs.PreferredRoles)
	prefs.AcceptedGraduationYears = nonNilInts(prefs.AcceptedGraduationYears)

	prefs.AllowedWorkModes = make([]domain.WorkMode, len(workModesRaw))
	for i, w := range workModesRaw {
		prefs.AllowedWorkModes[i] = domain.WorkMode(w)
	}
	prefs.PreferredCompanyTiers = make([]domain.CompanyTier, len(companyTiersRaw))
	for i, t := range companyTiersRaw {
		prefs.PreferredCompanyTiers[i] = domain.CompanyTier(t)
	}
	return &prefs, nil
}

func (s *candidateStore) UpsertPreferences(ctx context.Context, prefs *domain.Preferences) error {
	if prefs == nil {
		return fmt.Errorf("%w: preferences must not be nil", domain.ErrInvalidInput)
	}
	if prefs.ID == uuid.Nil {
		prefs.ID = uuid.New()
	}
	if prefs.StipendCurrency == "" {
		prefs.StipendCurrency = "INR"
	}
	if prefs.ApplicationMode == "" {
		prefs.ApplicationMode = domain.ModeAssisted
	}
	if prefs.CurrencyConversionRates == nil {
		prefs.CurrencyConversionRates = make(map[string]float64)
	}
	ratesRaw, err := json.Marshal(prefs.CurrencyConversionRates)
	if err != nil {
		return fmt.Errorf("%w: marshal currency_conversion_rates: %v", domain.ErrInvalidInput, err)
	}

	workModes := make([]string, len(prefs.AllowedWorkModes))
	for i, w := range prefs.AllowedWorkModes {
		workModes[i] = string(w)
	}
	companyTiers := make([]string, len(prefs.PreferredCompanyTiers))
	for i, t := range prefs.PreferredCompanyTiers {
		companyTiers[i] = string(t)
	}

	prefs.PreferredCities = nonNilStrings(prefs.PreferredCities)
	prefs.PreferredRoles = nonNilStrings(prefs.PreferredRoles)
	prefs.AcceptedGraduationYears = nonNilInts(prefs.AcceptedGraduationYears)

	err = s.db.QueryRow(ctx, `
		INSERT INTO preferences (
			id, candidate_id, min_stipend_monthly, stipend_currency,
			allow_undisclosed_stipend, allow_unpaid, currency_conversion_rates,
			preferred_cities, allowed_work_modes, preferred_roles, preferred_company_tiers,
			accepted_graduation_years, current_academic_year, min_relevance_score,
			max_daily_applications, application_mode, discovery_paused, applications_paused
		) VALUES (
			$1, $2, $3, $4,
			$5, $6, $7,
			$8, $9, $10, $11,
			$12, $13, $14,
			$15, $16, $17, $18
		)
		ON CONFLICT (candidate_id) DO UPDATE SET
			min_stipend_monthly = EXCLUDED.min_stipend_monthly,
			stipend_currency = EXCLUDED.stipend_currency,
			allow_undisclosed_stipend = EXCLUDED.allow_undisclosed_stipend,
			allow_unpaid = EXCLUDED.allow_unpaid,
			currency_conversion_rates = EXCLUDED.currency_conversion_rates,
			preferred_cities = EXCLUDED.preferred_cities,
			allowed_work_modes = EXCLUDED.allowed_work_modes,
			preferred_roles = EXCLUDED.preferred_roles,
			preferred_company_tiers = EXCLUDED.preferred_company_tiers,
			accepted_graduation_years = EXCLUDED.accepted_graduation_years,
			current_academic_year = EXCLUDED.current_academic_year,
			min_relevance_score = EXCLUDED.min_relevance_score,
			max_daily_applications = EXCLUDED.max_daily_applications,
			application_mode = EXCLUDED.application_mode,
			discovery_paused = EXCLUDED.discovery_paused,
			applications_paused = EXCLUDED.applications_paused,
			updated_at = now()
		RETURNING id, created_at, updated_at
	`,
		prefs.ID, prefs.CandidateID, prefs.MinStipendMonthly, prefs.StipendCurrency,
		prefs.AllowUndisclosedStipend, prefs.AllowUnpaid, ratesRaw,
		prefs.PreferredCities, workModes, prefs.PreferredRoles, companyTiers,
		prefs.AcceptedGraduationYears, prefs.CurrentAcademicYear, prefs.MinRelevanceScore,
		prefs.MaxDailyApplications, prefs.ApplicationMode, prefs.DiscoveryPaused, prefs.ApplicationsPaused,
	).Scan(&prefs.ID, &prefs.CreatedAt, &prefs.UpdatedAt)
	return mapDBError(err)
}

func (s *candidateStore) ListFacts(ctx context.Context, candidateID uuid.UUID, category *domain.FactCategory, status *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	clauses := []string{"candidate_id = $1"}
	args := []any{candidateID}
	argPos := 2

	if category != nil {
		clauses = append(clauses, fmt.Sprintf("category = $%d", argPos))
		args = append(args, string(*category))
		argPos++
	}
	if status != nil {
		clauses = append(clauses, fmt.Sprintf("verification_status = $%d", argPos))
		args = append(args, string(*status))
	}

	query := fmt.Sprintf(`
		SELECT id, candidate_id, category, fact_key, fact_value, proficiency, metadata,
		       source, verification_status, evidence_ref, recorded_at, created_at, updated_at
		FROM candidate_facts
		WHERE %s
		ORDER BY category ASC, recorded_at DESC, created_at DESC
	`, strings.Join(clauses, " AND "))

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	facts := []domain.CandidateFact{}
	for rows.Next() {
		var f domain.CandidateFact
		var metaRaw []byte
		if err := rows.Scan(
			&f.ID, &f.CandidateID, &f.Category, &f.FactKey, &f.FactValue,
			&f.Proficiency, &metaRaw, &f.Source, &f.VerificationStatus,
			&f.EvidenceRef, &f.RecordedAt, &f.CreatedAt, &f.UpdatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		f.Metadata = defaultJSON(metaRaw, "{}")
		facts = append(facts, f)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return facts, nil
}

func (s *candidateStore) CreateFact(ctx context.Context, fact *domain.CandidateFact) error {
	if fact == nil {
		return fmt.Errorf("%w: fact must not be nil", domain.ErrInvalidInput)
	}
	if fact.ID == uuid.Nil {
		fact.ID = uuid.New()
	}
	fact.Metadata = defaultJSON(fact.Metadata, "{}")
	if fact.VerificationStatus == "" {
		fact.VerificationStatus = domain.FactUnverified
	}
	err := s.db.QueryRow(ctx, `
		INSERT INTO candidate_facts (
			id, candidate_id, category, fact_key, fact_value, proficiency,
			metadata, source, verification_status, evidence_ref
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10
		)
		RETURNING recorded_at, created_at, updated_at
	`,
		fact.ID, fact.CandidateID, fact.Category, fact.FactKey, fact.FactValue, fact.Proficiency,
		fact.Metadata, fact.Source, fact.VerificationStatus, fact.EvidenceRef,
	).Scan(&fact.RecordedAt, &fact.CreatedAt, &fact.UpdatedAt)
	return mapDBError(err)
}

func (s *candidateStore) UpdateFact(ctx context.Context, fact *domain.CandidateFact) error {
	if fact == nil {
		return fmt.Errorf("%w: fact must not be nil", domain.ErrInvalidInput)
	}
	fact.Metadata = defaultJSON(fact.Metadata, "{}")
	err := s.db.QueryRow(ctx, `
		UPDATE candidate_facts
		SET category = $3,
		    fact_key = $4,
		    fact_value = $5,
		    proficiency = $6,
		    metadata = $7,
		    source = $8,
		    verification_status = $9,
		    evidence_ref = $10,
		    updated_at = now()
		WHERE id = $1 AND candidate_id = $2
		RETURNING updated_at
	`,
		fact.ID, fact.CandidateID, fact.Category, fact.FactKey, fact.FactValue, fact.Proficiency,
		fact.Metadata, fact.Source, fact.VerificationStatus, fact.EvidenceRef,
	).Scan(&fact.UpdatedAt)
	return mapDBError(err)
}

func (s *candidateStore) DeleteFact(ctx context.Context, candidateID, factID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM candidate_facts
		WHERE id = $1 AND candidate_id = $2
	`, factID, candidateID)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
