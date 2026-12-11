package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/platform"
)

type noopStore struct{}

func (noopStore) WithTx(_ context.Context, fn func(domain.Store) error) error { return fn(noopStore{}) }
func (noopStore) Ping(context.Context) error                                  { return nil }
func (noopStore) Auth() domain.AuthStore                                      { return nil }
func (noopStore) Tenants() domain.TenantStore                                 { return nil }
func (noopStore) Onboarding() domain.OnboardingStore                          { return nil }
func (noopStore) Candidates() domain.CandidateStore                           { return nil }
func (noopStore) Resumes() domain.ResumeStore                                 { return nil }
func (noopStore) Companies() domain.CompanyStore                              { return nil }
func (noopStore) Jobs() domain.JobStore                                       { return nil }
func (noopStore) Assessments() domain.AssessmentStore                         { return nil }
func (noopStore) Applications() domain.ApplicationStore                       { return nil }
func (noopStore) BrowserTasks() domain.BrowserTaskStore                       { return nil }
func (noopStore) Audit() domain.AuditStore                                    { return nil }

func TestRunServerGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cfg := config.Config{
		AppEnv:              "test",
		HTTPAddr:            "127.0.0.1:0",
		RequestTimeout:      5 * time.Second,
		ShutdownTimeout:     2 * time.Second,
		AuthSessionTTL:      time.Hour,
		AuthLoginRatePerMin: 10,
		APIRatePerMin:       60,
	}
	logger := platform.NewLoggerWithWriter(io.Discard, "info", "test")

	errCh := make(chan error, 1)
	go func() {
		errCh <- RunServer(ctx, cfg, logger, noopStore{}, nil, nil, func(context.Context) error { return nil })
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("unexpected shutdown error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down cleanly")
	}
}
