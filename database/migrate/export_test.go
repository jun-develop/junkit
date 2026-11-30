package migrate

// =============================================================================
// TEST HELPERS (no test scenarios)
// =============================================================================
//
// File: export_test.go
// Purpose: Re-export unexported helpers for black-box testing (package migrate_test).
//
// =============================================================================

// MigrationFileExport represents a discovered migration file for testing.
type MigrationFileExport struct {
	Version  int64
	Name     string
	UpPath   string
	DownPath string
}

// DiscoverMigrationsForTest re-exports discoverMigrations for black-box testing.
func (m *Migrator) DiscoverMigrationsForTest() ([]MigrationFileExport, error) {
	files, err := m.discoverMigrations()
	if err != nil {
		return nil, err
	}

	result := make([]MigrationFileExport, len(files))
	for i, f := range files {
		result[i] = MigrationFileExport{
			Version:  f.version,
			Name:     f.name,
			UpPath:   f.upPath,
			DownPath: f.downPath,
		}
	}

	return result, nil
}

// TableNameForTest returns the configured tableName.
func (m *Migrator) TableNameForTest() string {
	return m.tableName
}

// LockIDForTest returns the configured lockID.
func (m *Migrator) LockIDForTest() int64 {
	return m.lockID
}

// HasFunctionsFSForTest reports whether functionsFS is set.
func (m *Migrator) HasFunctionsFSForTest() bool {
	return m.functionsFS != nil
}
