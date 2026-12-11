package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX abstracts query execution across *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGStore implements domain.Store backed by PostgreSQL and pgxpool.
type PGStore struct {
	pool *pgxpool.Pool
	tx   pgx.Tx
	db   DBTX
}

// Compile-time check that PGStore implements domain.Store.
var _ domain.Store = (*PGStore)(nil)

// NewPGStore opens a pgxpool connection pool, verifies connectivity, and returns a PGStore.
func NewPGStore(ctx context.Context, databaseURL string) (*PGStore, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("%w: database URL must not be empty", domain.ErrInvalidInput)
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return NewPGStoreWithPool(pool), nil
}

// NewPGStoreWithPool wraps an existing *pgxpool.Pool in a PGStore.
func NewPGStoreWithPool(pool *pgxpool.Pool) *PGStore {
	return &PGStore{
		pool: pool,
		db:   pool,
	}
}

// Close closes the underlying connection pool if present.
func (s *PGStore) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// Pool returns the underlying *pgxpool.Pool.
func (s *PGStore) Pool() *pgxpool.Pool {
	return s.pool
}

// Ping verifies database connectivity.
func (s *PGStore) Ping(ctx context.Context) error {
	if s.tx != nil {
		var one int
		return s.tx.QueryRow(ctx, "SELECT 1").Scan(&one)
	}
	if s.pool == nil {
		return fmt.Errorf("%w: database pool is nil", domain.ErrInvalidInput)
	}
	return s.pool.Ping(ctx)
}

// WithTx executes fn inside a PostgreSQL transaction (or savepoint if already in a transaction).
func (s *PGStore) WithTx(ctx context.Context, fn func(domain.Store) error) error {
	var (
		tx  pgx.Tx
		err error
	)
	if s.tx != nil {
		tx, err = s.tx.Begin(ctx)
	} else {
		if s.pool == nil {
			return fmt.Errorf("%w: database pool is nil", domain.ErrInvalidInput)
		}
		tx, err = s.pool.Begin(ctx)
	}
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()

	txStore := &PGStore{
		pool: s.pool,
		tx:   tx,
		db:   tx,
	}
	if err := fn(txStore); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return fmt.Errorf("%w (rollback error: %v)", err, rbErr)
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// WithTenantTx executes fn inside a transaction with app.current_tenant_id set for PostgreSQL RLS.
func (s *PGStore) WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(domain.Store) error) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("%w: tenant_id is required", domain.ErrInvalidInput)
	}
	return s.WithTx(ctx, func(txStore domain.Store) error {
		pgTx := txStore.(*PGStore)
		if _, err := pgTx.db.Exec(ctx, "SELECT set_config('app.current_tenant_id', $1, true)", tenantID.String()); err != nil {
			return fmt.Errorf("set tenant RLS context: %w", err)
		}
		return fn(txStore)
	})
}

func (s *PGStore) Auth() domain.AuthStore {
	return &authStore{db: s.db}
}

func (s *PGStore) Tenants() domain.TenantStore {
	return &tenantStore{store: s, db: s.db}
}

func (s *PGStore) Onboarding() domain.OnboardingStore {
	return &onboardingStore{db: s.db}
}

func (s *PGStore) Candidates() domain.CandidateStore {
	return &candidateStore{db: s.db}
}

func (s *PGStore) Resumes() domain.ResumeStore {
	return &resumeStore{store: s, db: s.db}
}

func (s *PGStore) Companies() domain.CompanyStore {
	return &companyStore{db: s.db}
}

func (s *PGStore) Jobs() domain.JobStore {
	return &jobStore{store: s, db: s.db}
}

func (s *PGStore) Assessments() domain.AssessmentStore {
	return &assessmentStore{store: s, db: s.db}
}

func (s *PGStore) Applications() domain.ApplicationStore {
	return &applicationStore{store: s, db: s.db}
}

func (s *PGStore) BrowserTasks() domain.BrowserTaskStore {
	return &browserTaskStore{db: s.db}
}

func (s *PGStore) Audit() domain.AuditStore {
	return &auditStore{db: s.db}
}

// mapDBError translates pgx/PostgreSQL errors into canonical domain sentinel errors.
func mapDBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %v", domain.ErrNotFound, err)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.Message)
		case "23503", "23502", "23514", "22P02": // fk, not_null, check, invalid_text_representation
			return fmt.Errorf("%w: %s", domain.ErrInvalidInput, pgErr.Message)
		}
	}
	return err
}

func defaultJSON(raw json.RawMessage, fallback string) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(fallback)
	}
	return raw
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilInts(in []int) []int {
	if in == nil {
		return []int{}
	}
	return in
}

func clampLimit(limit, defaultLimit, maxLimit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		return maxLimit
	}
	return limit
}

func clampOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}
