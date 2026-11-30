package migrate_test

// =============================================================================
// TEST CASE OVERVIEW
// =============================================================================
//
// File: migrator_test.go
// Purpose: Verify Migrator options, discovery, sorting, and file-matching logic using in-memory fs.FS.
// Type: Unit
//
// Test functions: 5
// Total scenarios: 13
//
// #  Test Case                                              Scenario                              Expected Result
// 1  TestMigrator_Options_ConfiguresFields                  Default options                       Default table "schema_migrations", default lock ID
// 2  TestMigrator_Options_ConfiguresFields                  Custom options                        Fields overridden according to options
// 3  TestMigrator_DiscoverMigrations_ParsesAndSorts         000001_access                         Discovered with version 1 and matched downPath
// 4  TestMigrator_DiscoverMigrations_ParsesAndSorts         000002_users                          Discovered with version 2 and matched downPath
// 5  TestMigrator_DiscoverMigrations_ParsesAndSorts         000003_auth_tokens                    Discovered with version 3 and matched downPath
// 6  TestMigrator_DiscoverMigrations_ParsesAndSorts         000004_one_way                        Discovered with version 4 and empty downPath
// 7  TestMigrator_DiscoverMigrations_RejectsBadFilename     Missing sequence prefix               Returns error on missing version prefix
// 8  TestMigrator_DiscoverMigrations_RejectsBadFilename     Non-numeric sequence prefix           Returns error on invalid sequence number
// 9  TestMigrator_DiscoverMigrations_SortsSameVersionByName Same version, unpadded prefix         Sorted by version, then by name
// 10 TestMigrator_WithTableName_PanicsOnInvalidName         Plain identifier                      No panic
// 11 TestMigrator_WithTableName_PanicsOnInvalidName         Schema qualified                      No panic
// 12 TestMigrator_WithTableName_PanicsOnInvalidName         SQL injection                         Panics
// 13 TestMigrator_WithTableName_PanicsOnInvalidName         Quoted identifier                     Panics
//
// =============================================================================

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jun-develop/junkit/database/migrate"
)

func TestMigrator_Options_ConfiguresFields(t *testing.T) {
	tests := []struct {
		name          string
		opts          []migrate.Option
		wantTable     string
		wantLockID    int64
		wantFunctions bool
	}{
		{
			name:          "default options",
			opts:          nil,
			wantTable:     migrate.DefaultTableName,
			wantLockID:    migrate.DefaultLockID,
			wantFunctions: false,
		},
		{
			name: "custom options",
			opts: []migrate.Option{
				migrate.WithTableName("app_migrations"),
				migrate.WithLockID(987654321),
				migrate.WithFunctionsFS(fstest.MapFS{
					"functions/f_auth.sql": &fstest.MapFile{Data: []byte("CREATE FUNCTION...")},
				}),
			},
			wantTable:     "app_migrations",
			wantLockID:    987654321,
			wantFunctions: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := migrate.New(nil, fstest.MapFS{}, tt.opts...)
			if m.TableNameForTest() != tt.wantTable {
				t.Errorf("TableName = %s, want %s", m.TableNameForTest(), tt.wantTable)
			}
			if m.LockIDForTest() != tt.wantLockID {
				t.Errorf("LockID = %d, want %d", m.LockIDForTest(), tt.wantLockID)
			}
			if m.HasFunctionsFSForTest() != tt.wantFunctions {
				t.Errorf("HasFunctionsFS = %v, want %v", m.HasFunctionsFSForTest(), tt.wantFunctions)
			}
		})
	}
}

func TestMigrator_DiscoverMigrations_ParsesAndSorts(t *testing.T) {
	mockFS := fstest.MapFS{
		"migrations/000003_auth_tokens.up.sql":   &fstest.MapFile{Data: []byte("CREATE TABLE auth_tokens();")},
		"migrations/000003_auth_tokens.down.sql": &fstest.MapFile{Data: []byte("DROP TABLE auth_tokens;")},
		"migrations/000001_access.up.sql":        &fstest.MapFile{Data: []byte("CREATE TABLE access();")},
		"migrations/000001_access.down.sql":      &fstest.MapFile{Data: []byte("DROP TABLE access;")},
		"migrations/000002_users.up.sql":         &fstest.MapFile{Data: []byte("CREATE TABLE users();")},
		"migrations/000002_users.down.sql":       &fstest.MapFile{Data: []byte("DROP TABLE users;")},
		"migrations/000004_one_way.up.sql":       &fstest.MapFile{Data: []byte("CREATE TABLE one_way();")},
		// Note: 000004 has no matching down.sql
	}

	m := migrate.New(nil, mockFS)
	files, err := m.DiscoverMigrationsForTest()
	if err != nil {
		t.Fatalf("DiscoverMigrationsForTest unexpected error: %v", err)
	}

	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %d", len(files))
	}

	expected := []struct {
		version  int64
		name     string
		hasDown  bool
		downPath string
	}{
		{version: 1, name: "000001_access", hasDown: true, downPath: "migrations/000001_access.down.sql"},
		{version: 2, name: "000002_users", hasDown: true, downPath: "migrations/000002_users.down.sql"},
		{version: 3, name: "000003_auth_tokens", hasDown: true, downPath: "migrations/000003_auth_tokens.down.sql"},
		{version: 4, name: "000004_one_way", hasDown: false, downPath: ""},
	}

	for i, exp := range expected {
		t.Run(exp.name, func(t *testing.T) {
			got := files[i]
			if got.Version != exp.version {
				t.Errorf("[%d] Version = %d, want %d", i, got.Version, exp.version)
			}
			if got.Name != exp.name {
				t.Errorf("[%d] Name = %s, want %s", i, got.Name, exp.name)
			}
			if (got.DownPath != "") != exp.hasDown {
				t.Errorf("[%d] hasDown = %v, want %v", i, got.DownPath != "", exp.hasDown)
			}
			if got.DownPath != exp.downPath {
				t.Errorf("[%d] DownPath = %s, want %s", i, got.DownPath, exp.downPath)
			}
		})
	}
}

func TestMigrator_DiscoverMigrations_RejectsBadFilename(t *testing.T) {
	tests := []struct {
		name    string
		mockFS  fstest.MapFS
		wantErr string
	}{
		{
			name: "missing sequence prefix",
			mockFS: fstest.MapFS{
				"migrations/access.up.sql": &fstest.MapFile{Data: []byte("CREATE TABLE access();")},
			},
			wantErr: "invalid filename, expected prefix with version",
		},
		{
			name: "non-numeric sequence prefix",
			mockFS: fstest.MapFS{
				"migrations/abc_access.up.sql": &fstest.MapFile{Data: []byte("CREATE TABLE access();")},
			},
			wantErr: "invalid sequence number",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := migrate.New(nil, tt.mockFS)
			_, err := m.DiscoverMigrationsForTest()
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestMigrator_DiscoverMigrations_SortsSameVersionByName(t *testing.T) {
	mockFS := fstest.MapFS{
		"000005_zeta.up.sql":  &fstest.MapFile{Data: []byte("SELECT 1;")},
		"000005_alpha.up.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
		"000010_late.up.sql":  &fstest.MapFile{Data: []byte("SELECT 1;")},
		"9_unpadded.up.sql":   &fstest.MapFile{Data: []byte("SELECT 1;")},
	}

	files, err := migrate.New(nil, mockFS).DiscoverMigrationsForTest()
	if err != nil {
		t.Fatalf("DiscoverMigrationsForTest unexpected error: %v", err)
	}

	want := []string{"000005_alpha", "000005_zeta", "9_unpadded", "000010_late"}
	var got []string
	for _, f := range files {
		got = append(got, f.Name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestMigrator_WithTableName_PanicsOnInvalidName(t *testing.T) {
	tests := []struct {
		name      string
		table     string
		wantPanic bool
	}{
		{name: "plain identifier", table: "app_migrations", wantPanic: false},
		{name: "schema qualified", table: "audit.migrations", wantPanic: false},
		{name: "sql injection", table: "x; DROP TABLE users", wantPanic: true},
		{name: "quoted identifier", table: `"Migrations"`, wantPanic: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if got := recover() != nil; got != tt.wantPanic {
					t.Errorf("panic = %v, want %v", got, tt.wantPanic)
				}
			}()
			migrate.WithTableName(tt.table)
		})
	}
}
