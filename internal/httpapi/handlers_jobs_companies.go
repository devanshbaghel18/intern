package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *apiHandler) handleListCompanies(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.Companies().ListCompanies(r.Context())
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.Company{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleCreateCompany(w http.ResponseWriter, r *http.Request) {
	var input domain.Company
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "company name is required", nil)
		return
	}
	if input.ATSType == "" {
		input.ATSType = domain.ATSGeneric
	}
	switch input.ATSType {
	case domain.ATSGreenhouse, domain.ATSLever, domain.ATSAshby, domain.ATSGeneric, domain.ATSUnsupported:
	default:
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid ats_type", nil)
		return
	}
	if input.CompanyTier == "" {
		input.CompanyTier = domain.CompanyTierCredibleStartup
	}
	if input.ScanIntervalMinutes == 0 {
		input.ScanIntervalMinutes = 360
	}
	if input.ScanIntervalMinutes < 5 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "scan_interval_minutes must be >= 5", nil)
		return
	}
	if strings.TrimSpace(input.Slug) == "" {
		input.Slug = slugify(input.Name)
	}
	if len(input.Metadata) == 0 {
		input.Metadata = []byte(`{}`)
	}

	now := time.Now().UTC()
	input.ID = uuid.New()
	input.CreatedAt = now
	input.UpdatedAt = now
	if err := h.store.Companies().CreateCompany(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (h *apiHandler) handleGetCompany(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	c, err := h.store.Companies().GetCompany(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *apiHandler) handleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	existing, err := h.store.Companies().GetCompany(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var input domain.Company
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	input.ID = existing.ID
	input.CreatedAt = existing.CreatedAt
	if input.Slug == "" {
		input.Slug = existing.Slug
	}
	if input.Name == "" {
		input.Name = existing.Name
	}
	if input.ATSType == "" {
		input.ATSType = existing.ATSType
	}
	if input.CompanyTier == "" {
		input.CompanyTier = existing.CompanyTier
	}
	if input.ScanIntervalMinutes == 0 {
		input.ScanIntervalMinutes = existing.ScanIntervalMinutes
	}
	if len(input.Metadata) == 0 {
		input.Metadata = []byte(`{}`)
	}
	input.UpdatedAt = time.Now().UTC()

	if err := h.store.Companies().UpdateCompany(r.Context(), &input); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (h *apiHandler) handleDeleteCompany(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	if err := h.store.Companies().DeleteCompany(r.Context(), id); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *apiHandler) handleScanCompany(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	if _, err := h.store.Companies().GetCompany(r.Context(), id); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.enqueuer == nil {
		h.metrics.RecordDiscoveryScan("company", "error")
		writeError(w, r, http.StatusServiceUnavailable, "TASK_QUEUE_UNAVAILABLE", "task queue is not configured", nil)
		return
	}
	if err := h.enqueuer.EnqueueScanCompany(r.Context(), id, true, RequestIDFromContext(r.Context())); err != nil {
		h.metrics.RecordDiscoveryScan("company", "error")
		writeDomainError(w, r, err)
		return
	}
	h.metrics.RecordDiscoveryScan("company", "queued")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":     "queued",
		"company_id": id,
	})
}

func (h *apiHandler) handleListJobs(w http.ResponseWriter, r *http.Request) {
	var candPtr *uuid.UUID
	if candID, err := h.getCandidateID(r); err == nil {
		candPtr = &candID
	}

	q := r.URL.Query()
	filter := domain.JobFilter{
		Location: strings.TrimSpace(q.Get("location")),
		Role:     strings.TrimSpace(q.Get("role")),
		Query:    strings.TrimSpace(q.Get("q")),
		SortBy:   strings.TrimSpace(q.Get("sort")),
		Order:    strings.TrimSpace(q.Get("order")),
		Limit:    parseIntOrDefault(q.Get("limit"), 20, 1, 100),
		Offset:   parseIntOrDefault(q.Get("offset"), 0, 0, 100000),
	}
	if cid := strings.TrimSpace(q.Get("company_id")); cid != "" {
		parsed, ok := parseUUIDParam(w, r, cid, "company_id")
		if !ok {
			return
		}
		filter.CompanyID = &parsed
	}
	if ms := strings.TrimSpace(q.Get("min_stipend")); ms != "" {
		v, err := strconv.ParseInt(ms, 10, 64)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid min_stipend", nil)
			return
		}
		filter.MinStipend = &v
	}
	if wm := strings.TrimSpace(q.Get("work_mode")); wm != "" {
		mode := domain.WorkMode(wm)
		filter.WorkMode = &mode
	}
	if msc := strings.TrimSpace(q.Get("min_score")); msc != "" {
		v, err := strconv.Atoi(msc)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid min_score", nil)
			return
		}
		filter.MinScore = &v
	}
	if el := strings.TrimSpace(q.Get("eligibility")); el != "" {
		eo := domain.EligibilityOutcome(el)
		filter.Eligibility = &eo
	}
	if ps := strings.TrimSpace(q.Get("publication_status")); ps != "" {
		pub := domain.PublicationStatus(ps)
		filter.PublicationStatus = &pub
	}

	items, total, err := h.store.Jobs().ListJobs(r.Context(), candPtr, filter)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.JobWithAssessment{}
	}
	writeJSON(w, http.StatusOK, domain.Paginated[domain.JobWithAssessment]{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

func (h *apiHandler) handleJobStats(w http.ResponseWriter, r *http.Request) {
	var candPtr *uuid.UUID
	if candID, err := h.getCandidateID(r); err == nil {
		candPtr = &candID
	}
	stats, err := h.store.Jobs().GetJobStats(r.Context(), candPtr)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *apiHandler) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var candPtr *uuid.UUID
	if candID, err := h.getCandidateID(r); err == nil {
		candPtr = &candID
	}
	job, err := h.store.Jobs().GetJob(r.Context(), candPtr, id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *apiHandler) handleGetJobAssessment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	assess, err := h.store.Assessments().GetCurrentAssessment(r.Context(), id, candID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, assess)
}

func (h *apiHandler) handleReassessJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if _, err := h.store.Jobs().GetJob(r.Context(), &candID, id); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.enqueuer == nil {
		writeError(w, r, http.StatusServiceUnavailable, "TASK_QUEUE_UNAVAILABLE", "task queue is not configured", nil)
		return
	}
	if err := h.enqueuer.EnqueueAssessJob(r.Context(), id, candID, true); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued", "job_id": id})
}

func (h *apiHandler) handlePrepareJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if _, err := h.store.Jobs().GetJob(r.Context(), &candID, id); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.enqueuer == nil {
		writeError(w, r, http.StatusServiceUnavailable, "TASK_QUEUE_UNAVAILABLE", "task queue is not configured", nil)
		return
	}
	if err := h.enqueuer.EnqueuePrepareApplication(r.Context(), id, candID, false); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued", "job_id": id})
}

func parseIntOrDefault(raw string, def, min, max int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func slugify(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "company-" + uuid.NewString()[:8]
	}
	return out
}
