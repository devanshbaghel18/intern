package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/preparation/resume"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *apiHandler) getTenantID(r *http.Request) (uuid.UUID, error) {
	if tid, ok := auth.TenantIDFromContext(r.Context()); ok && tid != uuid.Nil {
		return tid, nil
	}
	return uuid.Nil, domain.ErrUnauthorized
}

// --- Multi-User Auth & Account Lifecycle ---

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

func (h *apiHandler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	res, err := h.authSvc.Register(r.Context(), req.Email, req.Password, req.FullName, r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	auth.SetSessionCookie(w, res.RawSessionToken, res.Session.ExpiresAt, h.authSvc.CookieSecure())
	resp := map[string]any{
		"token":      res.RawSessionToken,
		"expires_at": res.Session.ExpiresAt,
		"user":       res.User,
		"tenant":     res.Tenant,
	}
	// Expose verification token only in non-production environments for testability.
	if h.cfg.AppEnv != "production" {
		resp["verification_token"] = res.VerificationToken
	}
	writeJSON(w, http.StatusCreated, resp)
}

type tokenRequest struct {
	Token string `json:"token"`
}

func (h *apiHandler) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	user, err := h.authSvc.VerifyEmail(r.Context(), req.Token)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "verified", "user": user})
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

func (h *apiHandler) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	tok, err := h.authSvc.ForgotPassword(r.Context(), req.Email)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	resp := map[string]any{"status": "ok"}
	if h.cfg.AppEnv != "production" && tok != "" {
		resp["reset_token"] = tok
	}
	writeJSON(w, http.StatusOK, resp)
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (h *apiHandler) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if err := h.authSvc.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

func (h *apiHandler) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		unauthorizedHandler(w, r)
		return
	}
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var tenant *domain.Tenant
	if h.store.Tenants() != nil {
		tenant, _ = h.store.Tenants().GetTenant(r.Context(), tid)
	}
	hasResume := false
	profileConfirmed := false
	prefsConfigured := false

	if candID, err := h.getCandidateID(r); err == nil {
		if prof, err := h.store.Candidates().GetPrimaryProfile(r.Context()); err == nil && prof.ConfirmedAt != nil {
			profileConfirmed = true
		}
		if docs, err := h.store.Onboarding().ListResumeDocuments(r.Context(), tid, candID); err == nil && len(docs) > 0 {
			hasResume = true
		} else if vers, err := h.store.Resumes().ListResumes(r.Context(), candID); err == nil && len(vers) > 0 {
			hasResume = true
		}
		if prefs, err := h.store.Candidates().GetPreferences(r.Context(), candID); err == nil && prefs != nil {
			prefsConfigured = len(prefs.PreferredRoles) > 0 || len(prefs.PreferredCities) > 0 || prefs.MinStipendMonthly != nil
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user":   user,
		"tenant": tenant,
		"onboarding": map[string]bool{
			"has_resume":             hasResume,
			"profile_confirmed":      profileConfirmed,
			"preferences_configured": prefsConfigured,
		},
	})
}

type updateAccountRequest struct {
	FullName    *string `json:"full_name,omitempty"`
	NewPassword *string `json:"new_password,omitempty"`
}

func (h *apiHandler) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		unauthorizedHandler(w, r)
		return
	}
	var req updateAccountRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	cp := *user
	if req.FullName != nil {
		trimmed := strings.TrimSpace(*req.FullName)
		cp.FullName = &trimmed
	}
	if req.NewPassword != nil && *req.NewPassword != "" {
		hash, err := h.authSvc.HashPassword(*req.NewPassword)
		if err != nil {
			writeDomainError(w, r, err)
			return
		}
		cp.PasswordHash = hash
	}
	if err := h.store.Auth().UpdateUser(r.Context(), &cp); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": &cp})
}

func (h *apiHandler) handleExportAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		unauthorizedHandler(w, r)
		return
	}
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.store.Tenants() == nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "tenant store unavailable", nil)
		return
	}
	export, _, err := h.store.Tenants().ExportTenantData(r.Context(), tid, user.ID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, export)
}

func (h *apiHandler) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		unauthorizedHandler(w, r)
		return
	}
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.store.Tenants() == nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "tenant store unavailable", nil)
		return
	}
	keys, err := h.store.Tenants().DeleteTenantAndUser(r.Context(), tid, user.ID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.objectStorage != nil {
		for _, k := range keys {
			_ = h.objectStorage.DeleteObject(r.Context(), k)
		}
	}
	auth.ClearSessionCookie(w, h.authSvc.CookieSecure())
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Private ObjectStorage Resume Upload & Extraction Status ---

func (h *apiHandler) handleUploadResumeDocument(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.objectStorage == nil || h.store.Onboarding() == nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "object storage unavailable", nil)
		return
	}

	maxSize := h.cfg.MaxResumeSizeBytes
	if maxSize <= 0 {
		maxSize = resume.DefaultMaxResumeSizeBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+64*1024)
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid multipart form or file exceeds size limit", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "file field is required", nil)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "failed to read uploaded file", nil)
		return
	}
	mimeType, safeName, shaHex, err := resume.ValidateResumeBytes(header.Filename, data, maxSize)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}

	docID := uuid.New()
	objKey := fmt.Sprintf("tenants/%s/resumes/%s/%s", tid.String(), docID.String(), safeName)
	if err := h.objectStorage.PutObject(r.Context(), objKey, mimeType, data); err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to persist resume object", nil)
		return
	}

	doc := &domain.ResumeDocument{
		ID:               docID,
		TenantID:         tid,
		CandidateID:      candID,
		ObjectKey:        objKey,
		OriginalFilename: safeName,
		MimeType:         mimeType,
		FileSizeBytes:    int64(len(data)),
		SHA256Hash:       shaHex,
		ParsingStatus:    domain.ParsingPending,
	}
	if err := h.store.Onboarding().CreateResumeDocument(r.Context(), doc); err != nil {
		_ = h.objectStorage.DeleteObject(r.Context(), objKey)
		writeDomainError(w, r, err)
		return
	}

	if h.enqueuer != nil {
		_ = h.enqueuer.EnqueueResumeExtract(r.Context(), tid, candID, docID)
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"resume_document": doc,
		"parsing_status":  doc.ParsingStatus,
	})
}

func (h *apiHandler) handleGetResumeStatus(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid resume document id", nil)
		return
	}
	doc, err := h.store.Onboarding().GetResumeDocument(r.Context(), tid, docID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	ext, _ := h.store.Onboarding().GetLatestResumeExtraction(r.Context(), tid, docID)
	writeJSON(w, http.StatusOK, map[string]any{
		"resume_document": doc,
		"extraction":      ext,
	})
}

// --- Extracted Profile Review & Confirmation ---

func (h *apiHandler) handleGetExtractedProfile(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	ob := h.store.Onboarding()
	ext, _ := ob.GetLatestCandidateExtraction(r.Context(), tid, candID)
	pending := domain.VerificationPendingConfirmation
	skills, _ := ob.ListSkills(r.Context(), tid, candID, &pending)
	projects, _ := ob.ListProjects(r.Context(), tid, candID, &pending)
	education, _ := ob.ListEducation(r.Context(), tid, candID, &pending)
	experience, _ := ob.ListExperience(r.Context(), tid, candID, &pending)

	if skills == nil {
		skills = []domain.CandidateSkill{}
	}
	if projects == nil {
		projects = []domain.CandidateProject{}
	}
	if education == nil {
		education = []domain.CandidateEducation{}
	}
	if experience == nil {
		experience = []domain.CandidateExperience{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"extraction": ext,
		"skills":     skills,
		"projects":   projects,
		"education":  education,
		"experience": experience,
	})
}

type confirmProfileRequest struct {
	ExtractionID       *uuid.UUID  `json:"extraction_id,omitempty"`
	ConfirmSkillIDs    []uuid.UUID `json:"confirm_skill_ids,omitempty"`
	RejectSkillIDs     []uuid.UUID `json:"reject_skill_ids,omitempty"`
	ConfirmProjectIDs  []uuid.UUID `json:"confirm_project_ids,omitempty"`
	RejectProjectIDs   []uuid.UUID `json:"reject_project_ids,omitempty"`
	ConfirmEduIDs      []uuid.UUID `json:"confirm_education_ids,omitempty"`
	RejectEduIDs       []uuid.UUID `json:"reject_education_ids,omitempty"`
	ConfirmExpIDs      []uuid.UUID `json:"confirm_experience_ids,omitempty"`
	RejectExpIDs       []uuid.UUID `json:"reject_experience_ids,omitempty"`
	MarkProfileConfirm bool        `json:"mark_profile_confirmed"`
}

func (h *apiHandler) handleConfirmProfile(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var req confirmProfileRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}

	ob := h.store.Onboarding()
	for _, id := range req.ConfirmSkillIDs {
		_ = ob.UpdateSkillStatus(r.Context(), tid, candID, id, domain.VerificationConfirmed)
	}
	for _, id := range req.RejectSkillIDs {
		_ = ob.UpdateSkillStatus(r.Context(), tid, candID, id, domain.VerificationRejected)
	}
	for _, id := range req.ConfirmProjectIDs {
		_ = ob.UpdateProjectStatus(r.Context(), tid, candID, id, domain.VerificationConfirmed)
	}
	for _, id := range req.RejectProjectIDs {
		_ = ob.UpdateProjectStatus(r.Context(), tid, candID, id, domain.VerificationRejected)
	}
	for _, id := range req.ConfirmEduIDs {
		_ = ob.UpdateEducationStatus(r.Context(), tid, candID, id, domain.VerificationConfirmed)
	}
	for _, id := range req.RejectEduIDs {
		_ = ob.UpdateEducationStatus(r.Context(), tid, candID, id, domain.VerificationRejected)
	}
	for _, id := range req.ConfirmExpIDs {
		_ = ob.UpdateExperienceStatus(r.Context(), tid, candID, id, domain.VerificationConfirmed)
	}
	for _, id := range req.RejectExpIDs {
		_ = ob.UpdateExperienceStatus(r.Context(), tid, candID, id, domain.VerificationRejected)
	}
	if req.ExtractionID != nil {
		_ = ob.ConfirmResumeExtraction(r.Context(), tid, *req.ExtractionID)
	}
	if req.MarkProfileConfirm {
		if prof, err := h.store.Candidates().GetPrimaryProfile(r.Context()); err == nil {
			now := time.Now().UTC()
			prof.ConfirmedAt = &now
			_ = h.store.Candidates().UpsertProfile(r.Context(), prof)
		}
	}

	confirmed := domain.VerificationConfirmed
	skills, _ := ob.ListSkills(r.Context(), tid, candID, &confirmed)
	if skills == nil {
		skills = []domain.CandidateSkill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":           "confirmed",
		"confirmed_skills": skills,
	})
}

// --- Structured Skills CRUD ---

func (h *apiHandler) handleListSkills(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var status *domain.SkillVerificationStatus
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" {
		st := domain.SkillVerificationStatus(raw)
		status = &st
	}
	items, err := h.store.Onboarding().ListSkills(r.Context(), tid, candID, status)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.CandidateSkill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type skillInput struct {
	SkillName          string                         `json:"skill_name"`
	Category           string                         `json:"category"`
	Evidence           *string                        `json:"evidence,omitempty"`
	SourceSection      *string                        `json:"source_section,omitempty"`
	EvidenceType       domain.SkillEvidenceType       `json:"evidence_type"`
	Proficiency        string                         `json:"proficiency"`
	Confidence         float64                        `json:"confidence"`
	VerificationStatus domain.SkillVerificationStatus `json:"verification_status,omitempty"`
}

func (h *apiHandler) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var req skillInput
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if strings.TrimSpace(req.SkillName) == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "skill_name is required", nil)
		return
	}
	if req.VerificationStatus == "" {
		req.VerificationStatus = domain.VerificationConfirmed
	}
	if req.EvidenceType == "" {
		req.EvidenceType = domain.EvidenceExplicitMention
	}
	if req.Proficiency == "" {
		req.Proficiency = "FAMILIAR"
	}
	if req.Category == "" {
		req.Category = "technical"
	}
	sk := &domain.CandidateSkill{
		ID:                 uuid.New(),
		TenantID:           tid,
		CandidateID:        candID,
		SkillName:          strings.TrimSpace(req.SkillName),
		Category:           strings.TrimSpace(req.Category),
		Evidence:           req.Evidence,
		SourceSection:      req.SourceSection,
		EvidenceType:       req.EvidenceType,
		Proficiency:        req.Proficiency,
		Confidence:         req.Confidence,
		VerificationStatus: req.VerificationStatus,
	}
	if err := h.store.Onboarding().UpsertSkill(r.Context(), sk); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, sk)
}

func (h *apiHandler) handleUpdateSkill(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	skillID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid skill id", nil)
		return
	}
	var req skillInput
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	sk := &domain.CandidateSkill{
		ID:                 skillID,
		TenantID:           tid,
		CandidateID:        candID,
		SkillName:          strings.TrimSpace(req.SkillName),
		Category:           strings.TrimSpace(req.Category),
		Evidence:           req.Evidence,
		SourceSection:      req.SourceSection,
		EvidenceType:       req.EvidenceType,
		Proficiency:        req.Proficiency,
		Confidence:         req.Confidence,
		VerificationStatus: req.VerificationStatus,
	}
	if err := h.store.Onboarding().UpsertSkill(r.Context(), sk); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

func (h *apiHandler) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	tid, err := h.getTenantID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	skillID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid skill id", nil)
		return
	}
	if err := h.store.Onboarding().DeleteSkill(r.Context(), tid, candID, skillID); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
