package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *apiHandler) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *apiHandler) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dbOK := h.store != nil && h.store.Ping(ctx) == nil
	redisOK := h.redisPing != nil && h.redisPing(ctx) == nil
	status := http.StatusOK
	state := "ready"
	if !dbOK || !redisOK {
		status = http.StatusServiceUnavailable
		state = "degraded"
	}
	writeJSON(w, status, map[string]any{
		"status":   state,
		"database": dbOK,
		"redis":    redisOK,
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *apiHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	rawToken, sess, user, err := h.authSvc.Login(r.Context(), req.Email, req.Password, r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	auth.SetSessionCookie(w, rawToken, sess.ExpiresAt, h.authSvc.CookieSecure())
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      rawToken,
		"expires_at": sess.ExpiresAt,
		"user":       user,
	})
}

func (h *apiHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if rawToken, ok := auth.RawTokenFromContext(r.Context()); ok {
		_ = h.authSvc.Logout(r.Context(), rawToken)
	}
	auth.ClearSessionCookie(w, h.authSvc.CookieSecure())
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (h *apiHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		unauthorizedHandler(w, r)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *apiHandler) getCandidateID(r *http.Request) (uuid.UUID, error) {
	profile, err := h.store.Candidates().GetPrimaryProfile(r.Context())
	if err != nil {
		return uuid.Nil, err
	}
	return profile.ID, nil
}

func (h *apiHandler) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	profile, err := h.store.Candidates().GetPrimaryProfile(r.Context())
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (h *apiHandler) handlePutProfile(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	var input domain.CandidateProfile
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if strings.TrimSpace(input.FullName) == "" || strings.TrimSpace(input.Email) == "" ||
		strings.TrimSpace(input.Location) == "" || strings.TrimSpace(input.University) == "" ||
		strings.TrimSpace(input.Degree) == "" || strings.TrimSpace(input.Major) == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "full_name, email, location, university, degree, and major are required", nil)
		return
	}
	if input.CurrentAcademicYear < 1 || input.CurrentAcademicYear > 6 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "current_academic_year must be between 1 and 6", nil)
		return
	}
	if input.ExpectedGraduationYear < 2020 || input.ExpectedGraduationYear > 2040 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "expected_graduation_year must be between 2020 and 2040", nil)
		return
	}

	existing, err := h.store.Candidates().GetPrimaryProfile(r.Context())
	now := time.Now().UTC()
	if err == nil && existing != nil {
		input.ID = existing.ID
		input.UserID = existing.UserID
		input.CreatedAt = existing.CreatedAt
	} else {
		if input.ID == uuid.Nil {
			input.ID = uuid.New()
		}
		if user != nil {
			input.UserID = user.ID
		}
		input.CreatedAt = now
	}
	if input.Skills == nil {
		input.Skills = []string{}
	}
	if input.TechnicalInterests == nil {
		input.TechnicalInterests = []string{}
	}
	input.UpdatedAt = now

	if err := h.store.Candidates().UpsertProfile(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (h *apiHandler) handleSeedDefaultProfile(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	now := time.Now().UTC()

	existing, err := h.store.Candidates().GetPrimaryProfile(r.Context())
	if err == nil && existing != nil {
		prefs, pErr := h.store.Candidates().GetPreferences(r.Context(), existing.ID)
		if pErr != nil && errors.Is(pErr, domain.ErrNotFound) {
			prefs = defaultStarterPreferences(existing.ID, now)
			if err := h.store.Candidates().UpsertPreferences(r.Context(), prefs); err != nil {
				writeDomainError(w, r, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"profile":     existing,
			"preferences": prefs,
			"seeded":      false,
		})
		return
	}

	email := "candidate@example.edu"
	var userID uuid.UUID
	if user != nil {
		userID = user.ID
		if user.Email != "" {
			email = user.Email
		}
	}
	summary := "Second-year Computer Science & Engineering undergraduate focused on backend systems, distributed services, and cloud infrastructure."
	profile := &domain.CandidateProfile{
		ID:                     uuid.New(),
		UserID:                 userID,
		FullName:               "Starter Candidate",
		Email:                  email,
		Location:               "Bengaluru",
		University:             "Engineering University",
		Degree:                 "B.Tech CSE",
		Major:                  "Computer Science and Engineering",
		CurrentAcademicYear:    2,
		ExpectedGraduationYear: 2029,
		Summary:                &summary,
		Skills:                 []string{"Go", "Python", "PostgreSQL", "Docker", "REST APIs"},
		TechnicalInterests:     []string{"Backend Engineering", "Distributed Systems", "Infrastructure"},
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	prefs := defaultStarterPreferences(profile.ID, now)

	if err := h.store.WithTx(r.Context(), func(tx domain.Store) error {
		if err := tx.Candidates().UpsertProfile(r.Context(), profile); err != nil {
			return err
		}
		return tx.Candidates().UpsertPreferences(r.Context(), prefs)
	}); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"profile":     profile,
		"preferences": prefs,
		"seeded":      true,
	})
}

func defaultStarterPreferences(candidateID uuid.UUID, now time.Time) *domain.Preferences {
	return &domain.Preferences{
		ID:                      uuid.New(),
		CandidateID:             candidateID,
		MinStipendMonthly:       nil, // Explicitly nullable; never hardcoded
		StipendCurrency:         "INR",
		AllowUndisclosedStipend: false,
		AllowUnpaid:             false,
		CurrencyConversionRates: map[string]float64{},
		PreferredCities:         []string{"Bengaluru", "Remote"},
		AllowedWorkModes:        []domain.WorkMode{domain.WorkModeRemote, domain.WorkModeHybrid, domain.WorkModeOnsite},
		PreferredRoles:          []string{"Backend Engineering Intern", "Software Engineering Intern"},
		PreferredCompanyTiers:   []domain.CompanyTier{domain.CompanyTierEstablishedTech, domain.CompanyTierMidSized, domain.CompanyTierCredibleStartup},
		AcceptedGraduationYears: []int{2028, 2029},
		CurrentAcademicYear:     2,
		MinRelevanceScore:       60,
		MaxDailyApplications:    10,
		ApplicationMode:         domain.ModeAssisted,
		DiscoveryPaused:         false,
		ApplicationsPaused:      false,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
}

func (h *apiHandler) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	prefs, err := h.store.Candidates().GetPreferences(r.Context(), candID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (h *apiHandler) handlePutPreferences(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var input domain.Preferences
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if input.MinRelevanceScore < 0 || input.MinRelevanceScore > 100 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "min_relevance_score must be between 0 and 100", nil)
		return
	}
	if input.MaxDailyApplications < 0 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "max_daily_applications must be >= 0", nil)
		return
	}
	if input.ApplicationMode == "" {
		input.ApplicationMode = domain.ModeAssisted
	}
	switch input.ApplicationMode {
	case domain.ModeMonitor, domain.ModeAssisted, domain.ModeAuto:
	default:
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid application_mode", nil)
		return
	}

	now := time.Now().UTC()
	existing, err := h.store.Candidates().GetPreferences(r.Context(), candID)
	if err == nil && existing != nil {
		input.ID = existing.ID
		input.CreatedAt = existing.CreatedAt
	} else {
		if input.ID == uuid.Nil {
			input.ID = uuid.New()
		}
		input.CreatedAt = now
	}
	input.CandidateID = candID
	if input.StipendCurrency == "" {
		input.StipendCurrency = "INR"
	}
	if input.CurrencyConversionRates == nil {
		input.CurrencyConversionRates = map[string]float64{}
	}
	if input.PreferredCities == nil {
		input.PreferredCities = []string{}
	}
	if input.AllowedWorkModes == nil {
		input.AllowedWorkModes = []domain.WorkMode{}
	}
	if input.PreferredRoles == nil {
		input.PreferredRoles = []string{}
	}
	if input.PreferredCompanyTiers == nil {
		input.PreferredCompanyTiers = []domain.CompanyTier{}
	}
	if input.AcceptedGraduationYears == nil {
		input.AcceptedGraduationYears = []int{}
	}
	input.UpdatedAt = now

	if err := h.store.Candidates().UpsertPreferences(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (h *apiHandler) handleListFacts(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var catPtr *domain.FactCategory
	if c := strings.TrimSpace(r.URL.Query().Get("category")); c != "" {
		cat := domain.FactCategory(c)
		catPtr = &cat
	}
	var statusPtr *domain.FactVerificationStatus
	if s := strings.TrimSpace(r.URL.Query().Get("verification_status")); s != "" {
		st := domain.FactVerificationStatus(s)
		statusPtr = &st
	}
	facts, err := h.store.Candidates().ListFacts(r.Context(), candID, catPtr, statusPtr)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if facts == nil {
		facts = []domain.CandidateFact{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": facts})
}

func (h *apiHandler) handleCreateFact(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var input domain.CandidateFact
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if strings.TrimSpace(input.FactKey) == "" || strings.TrimSpace(input.FactValue) == "" || input.Category == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "category, fact_key, and fact_value are required", nil)
		return
	}
	now := time.Now().UTC()
	input.ID = uuid.New()
	input.CandidateID = candID
	if input.Source == "" {
		input.Source = "user"
	}
	if input.VerificationStatus == "" {
		input.VerificationStatus = domain.FactVerified
	}
	if len(input.Metadata) == 0 {
		input.Metadata = []byte(`{}`)
	}
	input.RecordedAt = now
	input.CreatedAt = now
	input.UpdatedAt = now

	if err := h.store.Candidates().CreateFact(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (h *apiHandler) handleUpdateFact(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	factID, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var input domain.CandidateFact
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	input.ID = factID
	input.CandidateID = candID
	if len(input.Metadata) == 0 {
		input.Metadata = []byte(`{}`)
	}
	input.UpdatedAt = time.Now().UTC()

	if err := h.store.Candidates().UpdateFact(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (h *apiHandler) handleDeleteFact(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	factID, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	if err := h.store.Candidates().DeleteFact(r.Context(), candID, factID); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
