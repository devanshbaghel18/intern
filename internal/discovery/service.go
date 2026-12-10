package discovery

import (
	"context"
	"log/slog"

	"github.com/devansh/internpilot/internal/discovery/adapters"
	"github.com/devansh/internpilot/internal/discovery/scheduling"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

// Service exposes the top-level discovery facade satisfying tasks.DiscoveryRunner.
type Service struct {
	scheduler *scheduling.Service
	store     domain.Store
}

// NewService constructs a top-level discovery Service.
func NewService(store domain.Store, registry *adapters.Registry, enqueuer domain.TaskEnqueuer, logger *slog.Logger, opts ...scheduling.Option) *Service {
	return &Service{
		scheduler: scheduling.NewService(store, registry, enqueuer, logger, opts...),
		store:     store,
	}
}

// ScanAll scans all enabled companies due for polling, isolating per-company failures.
func (s *Service) ScanAll(ctx context.Context, triggeredBy, requestID string) error {
	_, err := s.scheduler.ScanAllDue(ctx, triggeredBy, requestID)
	return err
}

// ScanCompany polls a single company's ATS or careers source.
func (s *Service) ScanCompany(ctx context.Context, companyID uuid.UUID, force bool, requestID string) error {
	_, err := s.scheduler.ScanCompany(ctx, companyID, force, requestID)
	return err
}

// VerifyJobFreshness re-scans the company owning jobID to refresh listing status.
func (s *Service) VerifyJobFreshness(ctx context.Context, jobID uuid.UUID) error {
	if s.store == nil || s.store.Jobs() == nil {
		return nil
	}
	jobWithAssess, err := s.store.Jobs().GetJob(ctx, nil, jobID)
	if err != nil {
		return err
	}
	_, err = s.scheduler.ScanCompany(ctx, jobWithAssess.Job.CompanyID, true, "verify-freshness")
	return err
}

// Scheduler returns the underlying scheduling.Service for detailed scan metrics.
func (s *Service) Scheduler() *scheduling.Service {
	return s.scheduler
}
