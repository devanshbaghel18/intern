package scheduling

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/devansh/internpilot/internal/discovery/adapters"
	"github.com/devansh/internpilot/internal/discovery/normalization"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

const defaultMinCompanyCooldown = 1 * time.Minute

// ScanCompanyResult summarizes a single company discovery scan.
type ScanCompanyResult struct {
	CompanyID         uuid.UUID
	DiscoveredTotal   int
	EngineeringStored int
	NewOrChanged      int
	RemovedMarked     int
	Skipped           bool
	SkipReason        string
	Unsupported       bool
}

// ScanAllResult summarizes a batch ScanAllDue execution.
type ScanAllResult struct {
	CompaniesAttempted int
	CompaniesSucceeded int
	CompaniesFailed    int
	Results            []ScanCompanyResult
}

// Service orchestrates company discovery polling, rate limiting, failure isolation,
// freshness detection, and downstream assessment enqueueing.
type Service struct {
	store             domain.Store
	registry          *adapters.Registry
	enqueuer          domain.TaskEnqueuer
	logger            *slog.Logger
	minCooldown       time.Duration
	engineeringOnly   bool
	nowFn             func() time.Time
	mu                sync.Mutex
	lastAttemptByComp map[uuid.UUID]time.Time
}

// Option configures a scheduling Service.
type Option func(*Service)

// WithMinCooldown sets the minimum per-company polling cooldown when force=false.
func WithMinCooldown(d time.Duration) Option {
	return func(s *Service) {
		if d >= 0 {
			s.minCooldown = d
		}
	}
}

// WithEngineeringFilter controls whether non-engineering postings are filtered out.
func WithEngineeringFilter(only bool) Option {
	return func(s *Service) {
		s.engineeringOnly = only
	}
}

// WithClock overrides the clock used for rate limiting and timestamps (for tests).
func WithClock(fn func() time.Time) Option {
	return func(s *Service) {
		if fn != nil {
			s.nowFn = fn
		}
	}
}

// NewService constructs a discovery scheduling Service.
func NewService(store domain.Store, registry *adapters.Registry, enqueuer domain.TaskEnqueuer, logger *slog.Logger, opts ...Option) *Service {
	if registry == nil {
		registry = adapters.NewDefaultRegistry(nil)
	}
	s := &Service{
		store:             store,
		registry:          registry,
		enqueuer:          enqueuer,
		logger:            logger,
		minCooldown:       defaultMinCompanyCooldown,
		engineeringOnly:   true,
		nowFn:             time.Now,
		lastAttemptByComp: make(map[uuid.UUID]time.Time),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ScanCompany polls a single company's ATS/careers source, upserts normalized jobs,
// marks missing jobs removed, and enqueues assessment for new/changed postings.
func (s *Service) ScanCompany(ctx context.Context, companyID uuid.UUID, force bool, requestID string) (ScanCompanyResult, error) {
	res := ScanCompanyResult{CompanyID: companyID}

	var candID *uuid.UUID
	if s.store.Candidates() != nil {
		if profile, err := s.store.Candidates().GetPrimaryProfile(ctx); err == nil && profile != nil {
			candID = &profile.ID
			if !force {
				if prefs, err := s.store.Candidates().GetPreferences(ctx, profile.ID); err == nil && prefs != nil && prefs.DiscoveryPaused {
					res.Skipped = true
					res.SkipReason = "discovery_paused"
					return res, nil
				}
			}
		}
	}

	company, err := s.store.Companies().GetCompany(ctx, companyID)
	if err != nil {
		return res, err
	}
	if !force && !company.Enabled {
		res.Skipped = true
		res.SkipReason = "company_disabled"
		return res, nil
	}

	if !force && !s.allowCompanyPoll(company) {
		res.Skipped = true
		res.SkipReason = "rate_limited"
		return res, nil
	}

	if company.ATSType == domain.ATSUnsupported {
		msg := "company ats_type is unsupported"
		_ = s.store.Companies().RecordScanResult(ctx, company.ID, &msg)
		res.Skipped = true
		res.Unsupported = true
		res.SkipReason = msg
		return res, nil
	}

	adapter, ok := s.registry.Get(company.ATSType)
	if !ok {
		msg := fmt.Sprintf("no adapter registered for ats_type %s", company.ATSType)
		_ = s.store.Companies().RecordScanResult(ctx, company.ID, &msg)
		res.Unsupported = true
		return res, fmt.Errorf("%w: %s", adapters.ErrUnsupportedSource, msg)
	}

	discovered, fetchErr := adapter.FetchJobs(ctx, *company)
	if fetchErr != nil {
		errMsg := fetchErr.Error()
		_ = s.store.Companies().RecordScanResult(ctx, company.ID, &errMsg)
		if errors.Is(fetchErr, adapters.ErrUnsupportedSource) {
			res.Unsupported = true
		}
		if s.logger != nil {
			s.logger.Warn("company discovery scan failed",
				"company_id", company.ID.String(),
				"company", company.Name,
				"request_id", requestID,
				"error", fetchErr,
			)
		}
		return res, fetchErr
	}

	res.DiscoveredTotal = len(discovered)
	activeBySource := make(map[string][]string)

	for i := range discovered {
		dj := discovered[i]
		activeBySource[dj.Source.SourceType] = append(activeBySource[dj.Source.SourceType], dj.Source.ExternalJobID)

		if s.engineeringOnly && !normalization.IsEngineeringRole(dj.Job.Title, string(dj.Job.RawMetadata)) {
			continue
		}

		savedJob, changed, upsertErr := s.store.Jobs().UpsertJobFromSource(ctx, &dj.Source, &dj.Job)
		if upsertErr != nil {
			errMsg := upsertErr.Error()
			_ = s.store.Companies().RecordScanResult(ctx, company.ID, &errMsg)
			return res, upsertErr
		}
		res.EngineeringStored++
		if changed {
			res.NewOrChanged++
			if s.enqueuer != nil && candID != nil && savedJob != nil {
				if enqErr := s.enqueuer.EnqueueAssessJob(ctx, savedJob.ID, *candID, false); enqErr != nil && s.logger != nil {
					s.logger.Warn("failed to enqueue job assessment",
						"job_id", savedJob.ID.String(),
						"error", enqErr,
					)
				}
			}
		}
	}

	if len(activeBySource) == 0 {
		if defaultSrc := sourceTypeForATS(company.ATSType); defaultSrc != "" {
			activeBySource[defaultSrc] = []string{}
		}
	}

	for srcType, extIDs := range activeBySource {
		removed, markErr := s.store.Jobs().MarkRemovedMissingSources(ctx, company.ID, srcType, extIDs)
		if markErr != nil {
			errMsg := markErr.Error()
			_ = s.store.Companies().RecordScanResult(ctx, company.ID, &errMsg)
			return res, markErr
		}
		res.RemovedMarked += removed
	}

	if err := s.store.Companies().RecordScanResult(ctx, company.ID, nil); err != nil {
		return res, err
	}
	return res, nil
}

// ScanAllDue polls all enabled companies due for a scan, isolating per-company failures
// so a single failing ATS or careers page never fails the rest of the batch.
func (s *Service) ScanAllDue(ctx context.Context, triggeredBy, requestID string) (ScanAllResult, error) {
	var summary ScanAllResult

	if s.store.Candidates() != nil {
		if profile, err := s.store.Candidates().GetPrimaryProfile(ctx); err == nil && profile != nil {
			if prefs, err := s.store.Candidates().GetPreferences(ctx, profile.ID); err == nil && prefs != nil && prefs.DiscoveryPaused {
				return summary, nil
			}
		}
	}

	companies, err := s.store.Companies().ListEnabledDueForScan(ctx)
	if err != nil {
		return summary, err
	}

	for _, comp := range companies {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		summary.CompaniesAttempted++
		r, scanErr := s.ScanCompany(ctx, comp.ID, false, requestID)
		summary.Results = append(summary.Results, r)
		if scanErr != nil {
			summary.CompaniesFailed++
			if s.logger != nil {
				s.logger.Warn("isolated company scan failure during ScanAllDue",
					"triggered_by", triggeredBy,
					"company_id", comp.ID.String(),
					"error", scanErr,
				)
			}
			continue
		}
		summary.CompaniesSucceeded++
	}
	return summary, nil
}

func (s *Service) allowCompanyPoll(company *domain.Company) bool {
	now := s.nowFn().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	if last, ok := s.lastAttemptByComp[company.ID]; ok && s.minCooldown > 0 && now.Sub(last) < s.minCooldown {
		return false
	}
	if company.LastScannedAt != nil {
		interval := time.Duration(company.ScanIntervalMinutes) * time.Minute
		if interval <= 0 {
			interval = s.minCooldown
		}
		if s.minCooldown > 0 && interval > s.minCooldown {
			// Enforce at least minCooldown; full cadence is controlled by NextScanAt
			if now.Sub(*company.LastScannedAt) < s.minCooldown {
				return false
			}
		}
	}
	s.lastAttemptByComp[company.ID] = now
	return true
}

func sourceTypeForATS(ats domain.ATSType) string {
	switch ats {
	case domain.ATSGreenhouse:
		return "greenhouse"
	case domain.ATSLever:
		return "lever"
	case domain.ATSAshby:
		return "ashby"
	case domain.ATSGeneric:
		return "careers_page"
	default:
		return ""
	}
}
