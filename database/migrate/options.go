package migrate

import (
	"fmt"
	"io/fs"
	"regexp"
)

const (
	// DefaultTableName is the default table storing executed migrations.
	DefaultTableName = "schema_migrations"

	// DefaultLockID is the default PostgreSQL advisory lock ID for migrations.
	DefaultLockID int64 = 7_316_420_195
)

// Option configures a Migrator instance.
type Option func(*Migrator)

// WithFunctionsFS configures an optional fs.FS containing idempotent SQL functions
// (e.g. CREATE OR REPLACE FUNCTION) to execute after migrations are applied.
func WithFunctionsFS(fsys fs.FS) Option {
	return func(m *Migrator) {
		m.functionsFS = fsys
	}
}

// tableNamePattern accepts "table" or "schema.table" made of plain SQL identifiers.
var tableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// WithTableName overrides the migration tracking table name ("table" or "schema.table").
// It panics on a name that is not a plain identifier, since the name is interpolated into SQL.
func WithTableName(name string) Option {
	if name != "" && !tableNamePattern.MatchString(name) {
		panic(fmt.Sprintf("migrate: invalid table name %q", name))
	}

	return func(m *Migrator) {
		if name != "" {
			m.tableName = name
		}
	}
}

// WithLockID sets the PostgreSQL advisory lock ID used to prevent concurrent migrations.
func WithLockID(id int64) Option {
	return func(m *Migrator) {
		m.lockID = id
	}
}
