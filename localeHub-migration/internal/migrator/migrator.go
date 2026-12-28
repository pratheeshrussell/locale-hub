package migrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const advisoryLockKey int64 = 7483920145123491 // Stable unique lock ID for LocaleHub migrations

// Migration represents a single SQL migration loaded from an fs.FS.
type Migration struct {
	Version  int
	Name     string
	Filename string
	SQL      string
	Checksum string
}

// AppliedMigration represents a recorded row in schema_migrations.
type AppliedMigration struct {
	Version   int
	Filename  string
	Checksum  string
	AppliedAt time.Time
}

// StatusEntry represents the combined state of a migration.
type StatusEntry struct {
	Version   int
	Filename  string
	Checksum  string
	Applied   bool
	AppliedAt *time.Time
	Drift     bool
}

// Runner executes embedded SQL migrations against PostgreSQL.
type Runner struct {
	pool   *pgxpool.Pool
	fsys   fs.FS
	logger *slog.Logger
}

// New creates a new migration runner.
func New(pool *pgxpool.Pool, fsys fs.FS, logger *slog.Logger) *Runner {
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{
		pool:   pool,
		fsys:   fsys,
		logger: logger,
	}
}

// Load parses and sorts all *.sql migrations from the filesystem.
func Load(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	var list []Migration
	seen := make(map[int]string)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		filename := entry.Name()
		parts := strings.SplitN(strings.TrimSuffix(filename, ".sql"), "_", 2)
		if len(parts) != 2 || parts[1] == "" {
			return nil, fmt.Errorf("invalid migration filename %q: expected NNNNNN_description.sql", filename)
		}
		version, err := strconv.Atoi(parts[0])
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q: %w", filename, err)
		}
		if prev, exists := seen[version]; exists {
			return nil, fmt.Errorf("duplicate migration version %d: %q and %q", version, prev, filename)
		}
		seen[version] = filename

		raw, err := fs.ReadFile(fsys, filename)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", filename, err)
		}
		sum := sha256.Sum256(raw)
		list = append(list, Migration{
			Version:  version,
			Name:     parts[1],
			Filename: filename,
			SQL:      string(raw),
			Checksum: hex.EncodeToString(sum[:]),
		})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Version < list[j].Version
	})
	return list, nil
}

// Up acquires a PostgreSQL advisory lock, verifies applied checksums, and applies all pending migrations.
func (r *Runner) Up(ctx context.Context) (int, error) {
	migrations, err := Load(r.fsys)
	if err != nil {
		return 0, err
	}

	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire db connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
		return 0, fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", advisoryLockKey)
	}()

	if err := ensureTable(ctx, conn); err != nil {
		return 0, err
	}

	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return 0, err
	}

	appliedCount := 0
	for _, m := range migrations {
		if existing, ok := applied[m.Version]; ok {
			if existing.Checksum != m.Checksum {
				return appliedCount, fmt.Errorf(
					"checksum mismatch for applied migration %d (%s): db=%s file=%s",
					m.Version, m.Filename, existing.Checksum, m.Checksum,
				)
			}
			continue
		}

		r.logger.Info("applying migration", "version", m.Version, "filename", m.Filename)
		start := time.Now()

		tx, err := conn.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return appliedCount, fmt.Errorf("begin tx for migration %d: %w", m.Version, err)
		}

		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			_ = tx.Rollback(ctx)
			return appliedCount, fmt.Errorf("execute migration %d (%s): %w", m.Version, m.Filename, err)
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version, filename, checksum) VALUES ($1, $2, $3)`,
			m.Version, m.Filename, m.Checksum,
		); err != nil {
			_ = tx.Rollback(ctx)
			return appliedCount, fmt.Errorf("record migration %d: %w", m.Version, err)
		}

		if err := tx.Commit(ctx); err != nil {
			return appliedCount, fmt.Errorf("commit migration %d: %w", m.Version, err)
		}

		appliedCount++
		r.logger.Info("applied migration",
			"version", m.Version,
			"filename", m.Filename,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}

	return appliedCount, nil
}

// Status returns the status of every known migration.
func (r *Runner) Status(ctx context.Context) ([]StatusEntry, error) {
	migrations, err := Load(r.fsys)
	if err != nil {
		return nil, err
	}

	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire db connection: %w", err)
	}
	defer conn.Release()

	if err := ensureTable(ctx, conn); err != nil {
		return nil, err
	}

	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}

	entries := make([]StatusEntry, 0, len(migrations))
	for _, m := range migrations {
		entry := StatusEntry{
			Version:  m.Version,
			Filename: m.Filename,
			Checksum: m.Checksum,
		}
		if existing, ok := applied[m.Version]; ok {
			t := existing.AppliedAt
			entry.Applied = true
			entry.AppliedAt = &t
			entry.Drift = existing.Checksum != m.Checksum
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Verify checks that all migrations are applied and none have checksum drift.
func (r *Runner) Verify(ctx context.Context) error {
	entries, err := r.Status(ctx)
	if err != nil {
		return err
	}
	var pending []string
	var drifted []string
	for _, e := range entries {
		if !e.Applied {
			pending = append(pending, e.Filename)
		} else if e.Drift {
			drifted = append(drifted, e.Filename)
		}
	}
	if len(drifted) > 0 {
		return fmt.Errorf("checksum drift detected for migrations: %s", strings.Join(drifted, ", "))
	}
	if len(pending) > 0 {
		return fmt.Errorf("pending migrations not yet applied: %s", strings.Join(pending, ", "))
	}
	return nil
}

func ensureTable(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INT PRIMARY KEY,
			filename   TEXT NOT NULL,
			checksum   CHAR(64) NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}
	return nil
}

func loadApplied(ctx context.Context, conn *pgxpool.Conn) (map[int]AppliedMigration, error) {
	rows, err := conn.Query(ctx, `SELECT version, filename, checksum, applied_at FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	result := make(map[int]AppliedMigration)
	for rows.Next() {
		var m AppliedMigration
		if err := rows.Scan(&m.Version, &m.Filename, &m.Checksum, &m.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		result[m.Version] = m
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return result, nil
}

// WaitForDatabase connects and retries Ping until the database is ready or timeout expires.
func WaitForDatabase(ctx context.Context, databaseURL string, timeout time.Duration, logger *slog.Logger) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	var lastErr error

	for {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			pingErr := pool.Ping(pingCtx)
			cancel()
			if pingErr == nil {
				return pool, nil
			}
			lastErr = pingErr
			pool.Close()
		} else {
			lastErr = err
		}

		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("database not ready after %s: %w", timeout, lastErr)
		}

		if logger != nil {
			logger.Info("waiting for database", "error", lastErr.Error())
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
}
