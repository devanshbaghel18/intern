package store

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	migrations "github.com/devansh/internpilot/db/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationLockID int64 = 738291045

// Migration represents a paired versioned SQL migration.
type Migration struct {
	Version int64
	Name    string
	UpSQL   string
	DownSQL string
}

// RunMigrations applies all pending embedded migrations from db/migrations.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	return MigrateUpFS(ctx, pool, migrations.FS)
}

// MigrateUp applies all pending embedded migrations on PGStore.
func (s *PGStore) MigrateUp(ctx context.Context) error {
	return MigrateUpFS(ctx, s.pool, migrations.FS)
}

// MigrateDown rolls back up to `steps` applied embedded migrations on PGStore.
// If steps <= 0, rolls back 1 migration.
func (s *PGStore) MigrateDown(ctx context.Context, steps int) error {
	return MigrateDownFS(ctx, s.pool, migrations.FS, steps)
}

// AppliedMigrations returns the sorted list of applied migration versions.
func (s *PGStore) AppliedMigrations(ctx context.Context) ([]int64, error) {
	return AppliedMigrationsPool(ctx, s.pool)
}

// AppliedMigrationsPool queries schema_migrations for applied version numbers.
func AppliedMigrationsPool(ctx context.Context, pool *pgxpool.Pool) ([]int64, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is nil")
	}
	var exists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
		)`).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check schema_migrations table: %w", err)
	}
	if !exists {
		return []int64{}, nil
	}
	rows, err := pool.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, fmt.Errorf("query applied migrations: %w", err)
	}
	defer rows.Close()

	versions := []int64{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan migration version: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate migration versions: %w", err)
	}
	return versions, nil
}

// ParseMigrations reads and validates versioned *.up.sql and *.down.sql files from fsys.
func ParseMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	byVersion := make(map[int64]*Migration)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		var (
			isUp   bool
			isDown bool
			stem   string
		)
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			isUp = true
			stem = strings.TrimSuffix(name, ".up.sql")
		case strings.HasSuffix(name, ".down.sql"):
			isDown = true
			stem = strings.TrimSuffix(name, ".down.sql")
		default:
			continue
		}

		parts := strings.SplitN(stem, "_", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid migration filename %q: expected NNNNNN_name.{up,down}.sql", name)
		}
		version, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q", name)
		}

		raw, err := fs.ReadFile(fsys, filepath.Clean(name))
		if err != nil {
			return nil, fmt.Errorf("read migration file %q: %w", name, err)
		}

		m, ok := byVersion[version]
		if !ok {
			m = &Migration{Version: version, Name: parts[1]}
			byVersion[version] = m
		} else if m.Name != parts[1] {
			return nil, fmt.Errorf("mismatched migration name for version %d: %q vs %q", version, m.Name, parts[1])
		}

		if isUp {
			m.UpSQL = string(raw)
		} else if isDown {
			m.DownSQL = string(raw)
		}
	}

	migrationsList := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if strings.TrimSpace(m.UpSQL) == "" {
			return nil, fmt.Errorf("migration %06d_%s is missing up SQL", m.Version, m.Name)
		}
		if strings.TrimSpace(m.DownSQL) == "" {
			return nil, fmt.Errorf("migration %06d_%s is missing down SQL", m.Version, m.Name)
		}
		migrationsList = append(migrationsList, *m)
	}

	sort.Slice(migrationsList, func(i, j int) bool {
		return migrationsList[i].Version < migrationsList[j].Version
	})
	return migrationsList, nil
}

// MigrateUpFS applies all unapplied migrations from fsys using schema_migrations.
func MigrateUpFS(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	if pool == nil {
		return fmt.Errorf("database pool is nil")
	}
	list, err := ParseMigrations(fsys)
	if err != nil {
		return err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		return err
	}

	applied, err := loadAppliedMap(ctx, conn)
	if err != nil {
		return err
	}

	for _, m := range list {
		if applied[m.Version] {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration %06d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, m.UpSQL); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("execute up migration %06d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.Version, m.Name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %06d_%s: %w", m.Version, m.Name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %06d_%s: %w", m.Version, m.Name, err)
		}
	}
	return nil
}

// MigrateDownFS rolls back up to `steps` applied migrations in reverse order.
func MigrateDownFS(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, steps int) error {
	if pool == nil {
		return fmt.Errorf("database pool is nil")
	}
	if steps <= 0 {
		steps = 1
	}
	list, err := ParseMigrations(fsys)
	if err != nil {
		return err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		return err
	}

	applied, err := loadAppliedMap(ctx, conn)
	if err != nil {
		return err
	}

	rolledBack := 0
	for i := len(list) - 1; i >= 0 && rolledBack < steps; i-- {
		m := list[i]
		if !applied[m.Version] {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin down migration %06d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, m.DownSQL); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("execute down migration %06d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, m.Version); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("remove migration record %06d_%s: %w", m.Version, m.Name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit down migration %06d_%s: %w", m.Version, m.Name, err)
		}
		rolledBack++
	}
	return nil
}

func ensureSchemaMigrationsTable(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}
	return nil
}

func loadAppliedMap(ctx context.Context, conn *pgxpool.Conn) (map[int64]bool, error) {
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int64]bool)
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan schema_migrations version: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return applied, nil
}
