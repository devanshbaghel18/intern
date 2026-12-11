package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// RouterDeps aggregates dependencies required by the HTTP API router.
type RouterDeps struct {
	Config          config.Config
	Logger          *slog.Logger
	Store           domain.Store
	AuthService     *auth.Service
	AppService      *application.Service
	Enqueuer        domain.TaskEnqueuer
	BrowserExecutor domain.BrowserExecutor
	ObjectStorage   domain.ObjectStorage
	RedisPing       func(ctx context.Context) error
	LoginLimiter    *auth.RateLimiter
	APILimiter      *auth.RateLimiter
}

type apiHandler struct {
	cfg             config.Config
	logger          *slog.Logger
	store           domain.Store
	authSvc         *auth.Service
	appSvc          *application.Service
	enqueuer        domain.TaskEnqueuer
	browserExecutor domain.BrowserExecutor
	objectStorage   domain.ObjectStorage
	redisPing       func(ctx context.Context) error
	metrics         *Metrics
}

// NewRouter constructs the Chi v5 HTTP router implementing docs/contracts/API.md.
func NewRouter(deps RouterDeps) http.Handler {
	timeout := deps.Config.RequestTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	loginLimiter := deps.LoginLimiter
	if loginLimiter == nil {
		loginLimiter = auth.NewRateLimiter(deps.Config.AuthLoginRatePerMin, 5)
	}
	apiLimiter := deps.APILimiter
	if apiLimiter == nil {
		apiLimiter = auth.NewRateLimiter(deps.Config.APIRatePerMin, 40)
	}

	metrics := NewMetrics()

	h := &apiHandler{
		cfg:             deps.Config,
		logger:          deps.Logger,
		store:           deps.Store,
		authSvc:         deps.AuthService,
		appSvc:          deps.AppService,
		enqueuer:        deps.Enqueuer,
		browserExecutor: deps.BrowserExecutor,
		objectStorage:   deps.ObjectStorage,
		redisPing:       deps.RedisPing,
		metrics:         metrics,
	}

	r := chi.NewRouter()
	r.Use(RequestIDMiddleware)
	r.Use(metrics.Middleware)
	r.Use(CORSMiddleware(deps.Config.CORSOrigins))
	r.Use(jsonRecoverer)
	r.Use(AccessLogMiddleware(deps.Logger))
	r.Use(middleware.Timeout(timeout))

	// Public health, readiness, and metrics endpoints
	r.Get("/healthz", h.handleHealthz)
	r.Get("/readyz", h.handleReadyz)
	r.Get("/metrics", metrics.Handler)

	r.Route("/api/v1", func(r chi.Router) {
		// Public auth routes with strict per-IP rate limiting
		r.With(loginLimiter.Middleware(auth.ClientIP, rateLimitedHandler)).Post("/auth/login", h.handleLogin)
		r.With(loginLimiter.Middleware(auth.ClientIP, rateLimitedHandler)).Post("/auth/register", h.handleRegister)
		r.With(loginLimiter.Middleware(auth.ClientIP, rateLimitedHandler)).Post("/auth/verify-email", h.handleVerifyEmail)
		r.With(loginLimiter.Middleware(auth.ClientIP, rateLimitedHandler)).Post("/auth/forgot-password", h.handleForgotPassword)
		r.With(loginLimiter.Middleware(auth.ClientIP, rateLimitedHandler)).Post("/auth/reset-password", h.handleResetPassword)

		// All remaining /api/v1/* endpoints require authentication
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAuth(deps.AuthService, unauthorizedHandler))
			r.Use(apiLimiter.Middleware(rateLimitSessionOrIP, rateLimitedHandler))

			r.Post("/auth/logout", h.handleLogout)
			r.Get("/auth/me", h.handleMe)

			// Account & GDPR/Privacy controls
			r.Get("/account", h.handleGetAccount)
			r.Put("/account", h.handleUpdateAccount)
			r.Get("/account/export", h.handleExportAccount)
			r.Delete("/account", h.handleDeleteAccount)

			// Candidate profile, preferences & facts
			r.Get("/profile", h.handleGetProfile)
			r.Put("/profile", h.handlePutProfile)
			r.Post("/profile/seed-default", h.handleSeedDefaultProfile)
			r.Get("/profile/extracted", h.handleGetExtractedProfile)
			r.Post("/profile/confirm", h.handleConfirmProfile)
			r.Get("/profile/skills", h.handleListSkills)
			r.Post("/profile/skills", h.handleCreateSkill)
			r.Put("/profile/skills/{id}", h.handleUpdateSkill)
			r.Delete("/profile/skills/{id}", h.handleDeleteSkill)
			r.Get("/preferences", h.handleGetPreferences)
			r.Put("/preferences", h.handlePutPreferences)
			r.Post("/profile/facts", h.handleCreateFact)
			r.Get("/profile/facts", h.handleListFacts)
			r.Put("/profile/facts/{id}", h.handleUpdateFact)
			r.Delete("/profile/facts/{id}", h.handleDeleteFact)

			// Resumes
			r.Get("/resumes", h.handleListResumes)
			r.Post("/resumes", h.handleUploadResume)
			r.Post("/resumes/upload", h.handleUploadResumeDocument)
			r.Get("/resumes/{id}", h.handleGetResume)
			r.Get("/resumes/{id}/status", h.handleGetResumeStatus)
			r.Put("/resumes/{id}", h.handleUpdateResume)
			r.Delete("/resumes/{id}", h.handleDeleteResume)
			r.Get("/resumes/{id}/download", h.handleDownloadResume)

			// Companies
			r.Get("/companies", h.handleListCompanies)
			r.Post("/companies", h.handleCreateCompany)
			r.Get("/companies/{id}", h.handleGetCompany)
			r.Put("/companies/{id}", h.handleUpdateCompany)
			r.Delete("/companies/{id}", h.handleDeleteCompany)
			r.Post("/companies/{id}/scan", h.handleScanCompany)

			// Jobs & Assessments
			r.Get("/jobs", h.handleListJobs)
			r.Get("/jobs/stats", h.handleJobStats)
			r.Get("/jobs/{id}", h.handleGetJob)
			r.Get("/jobs/{id}/assessment", h.handleGetJobAssessment)
			r.Post("/jobs/{id}/reassess", h.handleReassessJob)
			r.Post("/jobs/{id}/prepare", h.handlePrepareJob)

			// Applications & Review Queue
			r.Get("/applications", h.handleListApplications)
			r.Get("/applications/stats", h.handleApplicationStats)
			r.Get("/applications/{id}", h.handleGetApplication)
			r.Put("/applications/{id}/draft", h.handleUpdateDraft)
			r.Post("/applications/{id}/approve", h.handleApproveApplication)
			r.Post("/applications/{id}/reject", h.handleRejectApplication)
			r.Post("/applications/{id}/regenerate", h.handleRegenerateApplication)
			r.Post("/applications/{id}/status", h.handleUpdateApplicationStatus)
			r.Get("/applications/{id}/events", h.handleListApplicationEvents)

			// Control Plane & Activity
			r.Post("/control/discovery/scan", h.handleControlDiscoveryScan)
			r.Post("/control/discovery/pause", h.handleControlDiscoveryPause)
			r.Post("/control/applications/pause", h.handleControlApplicationsPause)
			r.Get("/control/status", h.handleControlStatus)
			r.Get("/activity", h.handleActivity)
		})
	})

	return r
}

func unauthorizedHandler(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", nil)
}

func rateLimitedHandler(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests", nil)
}

func rateLimitSessionOrIP(r *http.Request) string {
	if sess, ok := auth.SessionFromContext(r.Context()); ok {
		return "sess:" + sess.ID.String()
	}
	return "ip:" + auth.ClientIP(r)
}

func jsonRecoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "unexpected server error", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
