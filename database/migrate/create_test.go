package migrate_test

// =============================================================================
// TEST CASE OVERVIEW
// =============================================================================
//
// File: create_test.go
// Purpose: Verify migration file generation, sequence number incrementing, and input validation.
// Type: Unit
//
// Test functions: 3
// Total scenarios: 8
//
// #  Test Case                                Scenario                              Expected Result
// 1  TestCreate_ValidatesAndGeneratesFiles    First migration in empty dir          Generates 000001_name.up.sql and .down.sql with templates
// 2  TestCreate_ValidatesAndGeneratesFiles    Name with spaces and upper case       Normalizes to lowercase with underscores
// 3  TestCreate_DetectsExistingSequences      Existing migration sequence 000005    Increments to 000006
// 4  TestCreate_DetectsExistingSequences      Multiple non-sequential files        Picks maximum sequence and increments by 1
// 5  TestCreate_RejectsInvalidInput           Empty migration name                  Returns error "migration name cannot be empty"
// 6  TestCreate_RejectsInvalidInput           Whitespace only                       Returns error "migration name cannot be empty"
// 7  TestCreate_RejectsInvalidInput           Name with special characters          Returns error for invalid characters
// 8  TestCreate_RejectsInvalidInput           Non-existent root directory path      Creates directory and proceeds successfully
//
// =============================================================================

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jun-develop/junkit/database/migrate"
)

func TestCreate_ValidatesAndGeneratesFiles(t *testing.T) {
	tests := []struct {
		name         string
		inputName    string
		wantUpFile   string
		wantDownFile string
	}{
		{
			name:         "first migration in empty dir",
			inputName:    "create_users_table",
			wantUpFile:   "000001_create_users_table.up.sql",
			wantDownFile: "000001_create_users_table.down.sql",
		},
		{
			name:         "name with spaces and upper case",
			inputName:    "Add Roles To Users",
			wantUpFile:   "000002_add_roles_to_users.up.sql",
			wantDownFile: "000002_add_roles_to_users.down.sql",
		},
	}

	tmpDir := t.TempDir()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upPath, downPath, err := migrate.Create(tmpDir, tt.inputName)
			if err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}

			if filepath.Base(upPath) != tt.wantUpFile {
				t.Errorf("upPath = %s, want base %s", upPath, tt.wantUpFile)
			}
			if filepath.Base(downPath) != tt.wantDownFile {
				t.Errorf("downPath = %s, want base %s", downPath, tt.wantDownFile)
			}

			upContent, err := os.ReadFile(upPath)
			if err != nil {
				t.Fatalf("failed to read up file: %v", err)
			}
			if !strings.Contains(string(upContent), "-- Migration:") {
				t.Errorf("up template missing header comment: %s", string(upContent))
			}

			downContent, err := os.ReadFile(downPath)
			if err != nil {
				t.Fatalf("failed to read down file: %v", err)
			}
			if !strings.Contains(string(downContent), "-- Rollback for:") {
				t.Errorf("down template missing header comment: %s", string(downContent))
			}
		})
	}
}

func TestCreate_DetectsExistingSequences(t *testing.T) {
	tests := []struct {
		name          string
		existingFiles []string
		inputName     string
		wantBase      string
	}{
		{
			name:          "existing migration sequence 000005",
			existingFiles: []string{"000005_audit_logs.up.sql", "000005_audit_logs.down.sql"},
			inputName:     "create_orders",
			wantBase:      "000006_create_orders",
		},
		{
			name:          "multiple non-sequential files picks max",
			existingFiles: []string{"000001_a.up.sql", "000009_b.up.sql", "000003_c.up.sql"},
			inputName:     "payment_gateway",
			wantBase:      "000010_payment_gateway",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			for _, f := range tt.existingFiles {
				if err := os.WriteFile(filepath.Join(tmpDir, f), []byte(""), 0644); err != nil {
					t.Fatalf("failed to prepare existing file: %v", err)
				}
			}

			upPath, downPath, err := migrate.Create(tmpDir, tt.inputName)
			if err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}

			wantUp := tt.wantBase + ".up.sql"
			wantDown := tt.wantBase + ".down.sql"

			if filepath.Base(upPath) != wantUp {
				t.Errorf("upPath = %s, want %s", filepath.Base(upPath), wantUp)
			}
			if filepath.Base(downPath) != wantDown {
				t.Errorf("downPath = %s, want %s", filepath.Base(downPath), wantDown)
			}
		})
	}
}

func TestCreate_RejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name      string
		inputName string
		wantErr   string
	}{
		{
			name:      "empty migration name",
			inputName: "",
			wantErr:   "migration name cannot be empty",
		},
		{
			name:      "whitespace only",
			inputName: "   ",
			wantErr:   "migration name cannot be empty",
		},
		{
			name:      "name with special characters",
			inputName: "add_table!@#",
			wantErr:   "invalid migration name",
		},
	}

	tmpDir := t.TempDir()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := migrate.Create(tmpDir, tt.inputName)
			if err == nil {
				t.Fatalf("Create(%q) expected error, got nil", tt.inputName)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}

	t.Run("nested directory auto-creation", func(t *testing.T) {
		nestedDir := filepath.Join(tmpDir, "sub", "deep", "migrations")
		upPath, downPath, err := migrate.Create(nestedDir, "init_schema")
		if err != nil {
			t.Fatalf("Create in nested dir failed: %v", err)
		}
		if _, err := os.Stat(upPath); err != nil {
			t.Errorf("upPath file was not created: %v", err)
		}
		if _, err := os.Stat(downPath); err != nil {
			t.Errorf("downPath file was not created: %v", err)
		}
	})
}
