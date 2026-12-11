package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *apiHandler) actorID(r *http.Request) string {
	if u, ok := auth.UserFromContext(r.Context()); ok {
		return u.ID.String()
	}
	return "owner"
}

func (h *apiHandler) handleListApplications(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	q := r.URL.Query()
	filter := domain.ApplicationFilter{
		Limit:  parseIntOrDefault(q.Get("limit"), 20, 1, 100),
		Offset: parseIntOrDefault(q.Get("offset"), 0, 0, 100000),
	}
	if st := strings.TrimSpace(q.Get("status")); st != "" {
		s := domain.ApplicationStatus(st)
		filter.Status = &s
	}
	if cid := strings.TrimSpace(q.Get("company_id")); cid != "" {
		parsed, ok := parseUUIDParam(w, r, cid, "company_id")
		if !ok {
			return
		}
		filter.CompanyID = &parsed
	}

	items, total, err := h.store.Applications().ListApplications(r.Context(), candID, filter)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.Application{}
	}
	writeJSON(w, http.StatusOK, domain.Paginated[domain.Application]{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

func (h *apiHandler) handleApplicationStats(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	stats, err := h.store.Applications().GetApplicationStats(r.Context(), candID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *apiHandler) handleGetApplication(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	detail, err := h.appSvc.GetDetail(r.Context(), id, candID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *apiHandler) handleUpdateDraft(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var input application.UpdateDraftInput
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	app, err := h.appSvc.UpdateDraft(r.Context(), id, candID, h.actorID(r), RequestIDFromContext(r.Context()), auth.ClientIP(r), input)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (h *apiHandler) handleApproveApplication(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var input application.ApproveInput
	if r.Body != nil {
		if err := decodeJSONBody(r, &input); err != nil && err != io.EOF {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
			return
		}
	}
	res, err := h.appSvc.Approve(r.Context(), id, candID, h.actorID(r), RequestIDFromContext(r.Context()), auth.ClientIP(r), input)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type rejectRequest struct {
	Reason string `json:"reason"`
}

func (h *apiHandler) handleRejectApplication(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var input rejectRequest
	if r.Body != nil {
		if err := decodeJSONBody(r, &input); err != nil && err != io.EOF {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
			return
		}
	}
	app, err := h.appSvc.Reject(r.Context(), id, candID, h.actorID(r), input.Reason, RequestIDFromContext(r.Context()), auth.ClientIP(r))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (h *apiHandler) handleRegenerateApplication(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	app, err := h.store.Applications().GetApplication(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if app.CandidateID != candID {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	if h.enqueuer == nil {
		writeError(w, r, http.StatusServiceUnavailable, "TASK_QUEUE_UNAVAILABLE", "task queue is not configured", nil)
		return
	}
	if err := h.enqueuer.EnqueuePrepareApplication(r.Context(), app.JobID, candID, true); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued", "application_id": id})
}

type updateStatusRequest struct {
	Status          domain.ApplicationStatus `json:"status"`
	Message         string                   `json:"message,omitempty"`
	ConfirmationRef string                   `json:"confirmation_ref,omitempty"`
}

func (h *apiHandler) handleUpdateApplicationStatus(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var input updateStatusRequest
	if err := decodeJSONBody(r, &input); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
	if input.Status == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "status is required", nil)
		return
	}
	app, err := h.appSvc.UpdateOutcomeStatus(r.Context(), id, candID, input.Status, h.actorID(r), input.Message, input.ConfirmationRef, RequestIDFromContext(r.Context()), auth.ClientIP(r))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (h *apiHandler) handleListApplicationEvents(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	app, err := h.store.Applications().GetApplication(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if app.CandidateID != candID {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	events, err := h.store.Applications().ListEvents(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if events == nil {
		events = []domain.ApplicationEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": events})
}

func (h *apiHandler) handleControlDiscoveryScan(w http.ResponseWriter, r *http.Request) {
	if h.enqueuer == nil {
		h.metrics.RecordDiscoveryScan("all", "error")
		writeError(w, r, http.StatusServiceUnavailable, "TASK_QUEUE_UNAVAILABLE", "task queue is not configured", nil)
		return
	}
	reqID := RequestIDFromContext(r.Context())
	if err := h.enqueuer.EnqueueScanAll(r.Context(), "user", reqID); err != nil {
		h.metrics.RecordDiscoveryScan("all", "error")
		writeDomainError(w, r, err)
		return
	}
	h.metrics.RecordDiscoveryScan("all", "queued")
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued", "request_id": reqID})
}

type pauseRequest struct {
	Paused bool `json:"paused"`
}

func (h *apiHandler) handleControlDiscoveryPause(w http.ResponseWriter, r *http.Request) {
	h.handleTogglePause(w, r, true)
}

func (h *apiHandler) handleControlApplicationsPause(w http.ResponseWriter, r *http.Request) {
	h.handleTogglePause(w, r, false)
}

func (h *apiHandler) handleTogglePause(w http.ResponseWriter, r *http.Request, discovery bool) {
	var req pauseRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}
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
	now := time.Now().UTC()
	if discovery {
		prefs.DiscoveryPaused = req.Paused
	} else {
		prefs.ApplicationsPaused = req.Paused
	}
	prefs.UpdatedAt = now
	if err := h.store.Candidates().UpsertPreferences(r.Context(), prefs); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.store.Audit() != nil {
		action := "control.applications_pause"
		if discovery {
			action = "control.discovery_pause"
		}
		details, _ := json.Marshal(map[string]bool{"paused": req.Paused})
		reqID := RequestIDFromContext(r.Context())
		ip := auth.ClientIP(r)
		_ = h.store.Audit().Record(r.Context(), &domain.AuditLog{
			ID:           uuid.New(),
			ActorType:    "user",
			ActorID:      h.actorID(r),
			Action:       action,
			ResourceType: "preferences",
			ResourceID:   strPtr(prefs.ID.String()),
			RequestID:    &reqID,
			IPAddress:    &ip,
			Details:      details,
			CreatedAt:    now,
		})
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (h *apiHandler) handleControlStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	status := domain.ControlStatus{
		DatabaseHealthy:    h.store != nil && h.store.Ping(ctx) == nil,
		RedisHealthy:       h.redisPing != nil && h.redisPing(ctx) == nil,
		BrowserWorkerReady: h.browserExecutor != nil && h.browserExecutor.Health(ctx) == nil,
		ApplicationMode:    string(domain.ModeAssisted),
		Alerts:             []string{},
	}

	if candID, err := h.getCandidateID(r); err == nil {
		if prefs, err := h.store.Candidates().GetPreferences(ctx, candID); err == nil && prefs != nil {
			status.DiscoveryPaused = prefs.DiscoveryPaused
			status.ApplicationsPaused = prefs.ApplicationsPaused
			status.ApplicationMode = string(prefs.ApplicationMode)
			status.DailyLimit = prefs.MaxDailyApplications
		}
		if stats, err := h.store.Applications().GetApplicationStats(ctx, candID); err == nil && stats != nil {
			status.DailySubmitted = stats.SubmittedToday
		}
	}

	if h.store != nil && h.store.Companies() != nil {
		if companies, err := h.store.Companies().ListCompanies(ctx); err == nil {
			var latest *time.Time
			for _, c := range companies {
				if c.LastScannedAt != nil && (latest == nil || c.LastScannedAt.After(*latest)) {
					t := *c.LastScannedAt
					latest = &t
				}
				if c.LastError != nil && *c.LastError != "" && c.ConsecutiveFailures > 0 {
					status.Alerts = append(status.Alerts, "Company scan error ("+c.Name+"): "+*c.LastError)
				}
			}
			status.LastScanAt = latest
		}
	}

	if !status.DatabaseHealthy {
		status.Alerts = append(status.Alerts, "Database health check failed")
	}
	if !status.RedisHealthy {
		status.Alerts = append(status.Alerts, "Redis health check failed")
	}
	if !status.BrowserWorkerReady {
		status.Alerts = append(status.Alerts, "Browser worker unreachable")
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *apiHandler) handleActivity(w http.ResponseWriter, r *http.Request) {
	limit := parseIntOrDefault(r.URL.Query().Get("limit"), 50, 1, 200)
	logs, err := h.store.Audit().ListRecent(r.Context(), limit)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items := make([]domain.ActivityItem, 0, len(logs))
	for _, l := range logs {
		items = append(items, domain.ActivityItem{
			ID:         l.ID,
			Kind:       "audit_log",
			Title:      l.Action,
			Message:    l.ActorType + " " + l.Action + " on " + l.ResourceType,
			ResourceID: l.ResourceID,
			Metadata:   l.Details,
			CreatedAt:  l.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func strPtr(s string) *string { return &s }
