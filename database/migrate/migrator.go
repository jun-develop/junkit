package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/jun-develop/junkit/database/postgres"
)

// rollbackAll is the step count Refresh and Reset pass to Rollback to undo every applied migration.
const rollbackAll = math.MaxInt32

// Migrator manages applying and rolling back database migrations tracked by batch.
type Migrator struct {
	db           *postgres.DB
	migrationsFS fs.FS
	functionsFS  fs.FS
	tableName    string
	lockID       int64
}

// New creates a new Migrator instance.
//
// Usage:
//
//	m := migrate.New(db, migrationsFS, migrate.WithFunctionsFS(functionsFS))
func New(db *postgres.DB, migrationsFS fs.FS, opts ...Option) *Migrator {
	m := &Migrator{
		db:           db,
		migrationsFS: migrationsFS,
		tableName:    DefaultTableName,
		lockID:       DefaultLockID,
	}

	for _, opt := range opts {
		opt(m)
	}

	return m
}

// Migrate applies all pending migrations in a new batch and returns their names, then re-runs
// every SQL function file (they must be idempotent, e.g. CREATE OR REPLACE FUNCTION).
// If steps is provided and > 0, it applies at most that many migrations.
//
// Usage:
//
//	applied, err := migrator.Migrate(ctx)
//
// Or apply a specific number of steps:
//
//	applied, err := migrator.Migrate(ctx, 1)
func (m *Migrator) Migrate(ctx context.Context, steps ...int) ([]string, error) {
	if err := m.ensureTable(ctx); err != nil {
		return nil, fmt.Errorf("migrate: ensure table: %w", err)
	}

	allMigrations, err := m.discoverMigrations()
	if err != nil {
		return nil, fmt.Errorf("migrate: discover: %w", err)
	}

	appliedSet, err := m.appliedMigrationNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: read applied: %w", err)
	}

	var pending []migrationFile
	for _, file := range allMigrations {
		if !appliedSet[file.name] {
			pending = append(pending, file)
		}
	}

	if len(steps) > 0 && steps[0] > 0 && len(pending) > steps[0] {
		pending = pending[:steps[0]]
	}

	var applied []string
	batch := 0
	for _, file := range pending {
		sqlBytes, err := fs.ReadFile(m.migrationsFS, file.upPath)
		if err != nil {
			return applied, fmt.Errorf("migrate: read %s: %w", file.upPath, err)
		}

		ran := false
		err = m.db.WithTransaction(ctx, func(txCtx context.Context) error {
			if err := m.lockForMigration(txCtx); err != nil {
				return err
			}

			done, err := m.isApplied(txCtx, file.name)
			if err != nil || done {
				return err
			}

			if batch == 0 {
				if batch, err = m.nextBatchNumber(txCtx); err != nil {
					return fmt.Errorf("get next batch: %w", err)
				}
			}

			if err := m.exec(txCtx, string(sqlBytes)); err != nil {
				return fmt.Errorf("execute %s: %w", file.upPath, err)
			}

			insertSQL := fmt.Sprintf(
				"INSERT INTO %s (version, migration, batch, applied_at) VALUES ($1, $2, $3, NOW())",
				m.tableName,
			)
			if err := m.exec(txCtx, insertSQL, file.version, file.name, batch); err != nil {
				return err
			}

			ran = true
			return nil
		})

		if err != nil {
			return applied, fmt.Errorf("migration %s failed: %w", file.name, err)
		}

		if ran {
			applied = append(applied, file.name)
		}
	}

	if m.functionsFS != nil {
		if err := m.applyFunctions(ctx); err != nil {
			return applied, fmt.Errorf("migrate: apply functions: %w", err)
		}
	}

	return applied, nil
}

// Rollback undoes the last batch of migrations (if rollbackBatch is true)
// or the last N applied migrations specified by steps (defaulting to 1).
//
// Usage:
//
// Roll back the latest batch:
//
//	reverted, err := migrator.Rollback(ctx, 0, true)
//
// Or roll back a specific number of steps:
//
//	reverted, err := migrator.Rollback(ctx, 1, false)
func (m *Migrator) Rollback(ctx context.Context, steps int, rollbackBatch bool) ([]string, error) {
	if err := m.ensureTable(ctx); err != nil {
		return nil, fmt.Errorf("rollback: ensure table: %w", err)
	}

	allMigrations, err := m.discoverMigrations()
	if err != nil {
		return nil, fmt.Errorf("rollback: discover: %w", err)
	}

	migrationMap := make(map[string]migrationFile, len(allMigrations))
	for _, file := range allMigrations {
		migrationMap[file.name] = file
	}

	// Newest first: latest batch, then reverse of the (version, name) order Migrate applies in.
	var targets []string
	if rollbackBatch {
		targets, err = m.queryNames(ctx, fmt.Sprintf(
			"SELECT migration FROM %[1]s WHERE batch = (SELECT MAX(batch) FROM %[1]s) ORDER BY version DESC, migration DESC",
			m.tableName,
		))
	} else {
		if steps <= 0 {
			steps = 1
		}
		targets, err = m.queryNames(ctx, fmt.Sprintf(
			"SELECT migration FROM %s ORDER BY batch DESC, version DESC, migration DESC LIMIT $1",
			m.tableName,
		), steps)
	}

	if err != nil {
		return nil, fmt.Errorf("rollback: query targets: %w", err)
	}

	var rolledBack []string
	for _, target := range targets {
		file, exists := migrationMap[target]
		if !exists || file.downPath == "" {
			return rolledBack, fmt.Errorf("down migration file not found for %s", target)
		}

		sqlBytes, err := fs.ReadFile(m.migrationsFS, file.downPath)
		if err != nil {
			return rolledBack, fmt.Errorf("read down file %s: %w", file.downPath, err)
		}

		ran := false
		err = m.db.WithTransaction(ctx, func(txCtx context.Context) error {
			if err := m.lockForMigration(txCtx); err != nil {
				return err
			}

			stillApplied, err := m.isApplied(txCtx, target)
			if err != nil || !stillApplied {
				return err
			}

			if err := m.exec(txCtx, string(sqlBytes)); err != nil {
				return fmt.Errorf("execute down %s: %w", file.downPath, err)
			}

			deleteSQL := fmt.Sprintf("DELETE FROM %s WHERE migration = $1", m.tableName)
			if err := m.exec(txCtx, deleteSQL, target); err != nil {
				return err
			}

			ran = true
			return nil
		})

		if err != nil {
			return rolledBack, fmt.Errorf("rollback %s failed: %w", target, err)
		}

		if ran {
			rolledBack = append(rolledBack, target)
		}
	}

	return rolledBack, nil
}

// Status returns a list of all discovered migrations along with their applied status.
//
// Usage:
//
//	records, err := migrator.Status(ctx)
func (m *Migrator) Status(ctx context.Context) ([]Record, error) {
	if err := m.ensureTable(ctx); err != nil {
		return nil, fmt.Errorf("status: ensure table: %w", err)
	}

	allMigrations, err := m.discoverMigrations()
	if err != nil {
		return nil, fmt.Errorf("status: discover: %w", err)
	}

	query := fmt.Sprintf("SELECT version, migration, batch, applied_at FROM %s", m.tableName)
	rows, err := m.db.Executor(ctx).Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("status: query applied: %w", err)
	}

	appliedRecords, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Record, error) {
		r := Record{Status: "Applied"}
		err := row.Scan(&r.Version, &r.Name, &r.Batch, &r.AppliedAt)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("status: scan applied: %w", err)
	}

	appliedMap := make(map[string]Record, len(appliedRecords))
	for _, r := range appliedRecords {
		appliedMap[r.Name] = r
	}

	records := make([]Record, 0, len(allMigrations))
	for _, file := range allMigrations {
		if record, ok := appliedMap[file.name]; ok {
			records = append(records, record)
		} else {
			records = append(records, Record{
				Version: file.version,
				Name:    file.name,
				Batch:   0,
				Status:  "Pending",
			})
		}
	}

	return records, nil
}

// Refresh rolls back all applied migrations and re-runs them all in a single fresh batch.
//
// Usage:
//
//	applied, err := migrator.Refresh(ctx)
func (m *Migrator) Refresh(ctx context.Context) ([]string, error) {
	if _, err := m.Rollback(ctx, rollbackAll, false); err != nil {
		return nil, fmt.Errorf("refresh: rollback all: %w", err)
	}

	return m.Migrate(ctx)
}

// Reset rolls back all applied migrations without re-running them.
//
// Usage:
//
//	reverted, err := migrator.Reset(ctx)
func (m *Migrator) Reset(ctx context.Context) ([]string, error) {
	return m.Rollback(ctx, rollbackAll, false)
}

// ensureTable creates the migrations table if it does not already exist.
func (m *Migrator) ensureTable(ctx context.Context) error {
	createSQL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
    id         SERIAL PRIMARY KEY,
    version    BIGINT NOT NULL,
    migration  VARCHAR(255) NOT NULL UNIQUE,
    batch      INT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);`, m.tableName)

	return m.db.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := m.lockForMigration(txCtx); err != nil {
			return err
		}

		return m.exec(txCtx, createSQL)
	})
}

// discoverMigrations scans and returns all migration files paired (.up/.down) and sorted by version.
func (m *Migrator) discoverMigrations() ([]migrationFile, error) {
	var files []migrationFile
	downs := make(map[string]string)

	err := fs.WalkDir(m.migrationsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		base := path.Base(p)
		if name, ok := strings.CutSuffix(base, ".down.sql"); ok {
			downs[name] = p
			return nil
		}

		name, ok := strings.CutSuffix(base, ".up.sql")
		if !ok {
			return nil
		}

		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return fmt.Errorf("migration %s: invalid filename, expected prefix with version (e.g. 000001_name.up.sql)", p)
		}

		ver, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			return fmt.Errorf("migration %s: invalid sequence number: %w", p, err)
		}

		files = append(files, migrationFile{version: ver, name: name, upPath: p})
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range files {
		files[i].downPath = downs[files[i].name]
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].version != files[j].version {
			return files[i].version < files[j].version
		}
		return files[i].name < files[j].name
	})

	return files, nil
}

// appliedMigrationNames returns a set of all migration names already applied to the database.
func (m *Migrator) appliedMigrationNames(ctx context.Context) (map[string]bool, error) {
	names, err := m.queryNames(ctx, fmt.Sprintf("SELECT migration FROM %s", m.tableName))
	if err != nil {
		return nil, err
	}

	applied := make(map[string]bool, len(names))
	for _, name := range names {
		applied[name] = true
	}

	return applied, nil
}

// queryNames runs a query returning a single text column and collects the results into a slice.
func (m *Migrator) queryNames(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := m.db.Executor(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// isApplied reports whether a migration with the given name has been applied.
func (m *Migrator) isApplied(ctx context.Context, name string) (bool, error) {
	var exists bool
	query := fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE migration = $1)", m.tableName)
	err := m.db.Executor(ctx).QueryRow(ctx, query, name).Scan(&exists)
	return exists, err
}

// nextBatchNumber returns the next batch number for grouping applied migrations.
func (m *Migrator) nextBatchNumber(ctx context.Context) (int, error) {
	query := fmt.Sprintf("SELECT COALESCE(MAX(batch), 0) + 1 FROM %s", m.tableName)
	var nextBatch int
	err := m.db.Executor(ctx).QueryRow(ctx, query).Scan(&nextBatch)
	return nextBatch, err
}

// lockForMigration acquires an advisory transaction lock and disables statement timeout.
func (m *Migrator) lockForMigration(ctx context.Context) error {
	if err := m.exec(ctx, "SELECT pg_advisory_xact_lock($1)", m.lockID); err != nil {
		return fmt.Errorf("take migration lock: %w", err)
	}

	return m.exec(ctx, "SET LOCAL statement_timeout = 0")
}

// applyFunctions executes all standalone SQL function files in alphabetical order within a transaction.
func (m *Migrator) applyFunctions(ctx context.Context) error {
	var funcs []string
	err := fs.WalkDir(m.functionsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		if strings.HasSuffix(p, ".sql") && !strings.HasSuffix(p, ".up.sql") && !strings.HasSuffix(p, ".down.sql") {
			funcs = append(funcs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}

	sort.Strings(funcs)

	return m.db.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := m.lockForMigration(txCtx); err != nil {
			return err
		}

		for _, f := range funcs {
			sqlBytes, err := fs.ReadFile(m.functionsFS, f)
			if err != nil {
				return err
			}

			if err := m.exec(txCtx, string(sqlBytes)); err != nil {
				return fmt.Errorf("function %s: %w", f, err)
			}
		}

		return nil
	})
}

// exec executes an SQL statement using the current transaction or database executor.
func (m *Migrator) exec(ctx context.Context, sql string, args ...any) error {
	_, err := m.db.Executor(ctx).Exec(ctx, sql, args...)
	return err
}
