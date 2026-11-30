package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jun-develop/junkit/scaffold"
)

var migrationNameRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Create generates a new migration pair (up and down SQL files) inside dir.
// It detects the latest numeric sequence prefix and increments it.
//
// Usage:
//
//	upPath, downPath, err := migrate.Create("internal/database/primary/migrations", "create_orders_table")
func Create(dir, name string) (upPath, downPath string, err error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return "", "", fmt.Errorf("migration name cannot be empty")
	}

	cleanName = strings.ToLower(strings.ReplaceAll(cleanName, " ", "_"))
	if !migrationNameRegex.MatchString(cleanName) {
		return "", "", fmt.Errorf("invalid migration name %q: only alphanumeric, underscore, and dash are allowed", cleanName)
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", fmt.Errorf("create migration directory %s: %w", dir, err)
	}

	seq, err := scaffold.NextMigrationSeq(dir)
	if err != nil {
		return "", "", err
	}

	baseName := seq + "_" + cleanName
	upPath = filepath.Join(dir, baseName+".up.sql")
	downPath = filepath.Join(dir, baseName+".down.sql")

	upTemplate := fmt.Sprintf(`-- Migration: %s
-- Created at: %s

-- Write your UP migration SQL here (DDL / DML statements)
`, baseName, time.Now().Format(time.RFC3339))

	downTemplate := fmt.Sprintf(`-- Rollback for: %s

-- Write your DOWN rollback SQL here (e.g. DROP TABLE / DROP COLUMN)
`, baseName)

	if err := writeNewFile(upPath, upTemplate); err != nil {
		return "", "", fmt.Errorf("write up migration %s: %w", upPath, err)
	}

	if err := writeNewFile(downPath, downTemplate); err != nil {
		_ = os.Remove(upPath)
		return "", "", fmt.Errorf("write down migration %s: %w", downPath, err)
	}

	return upPath, downPath, nil
}

// writeNewFile writes content to a file that must not exist yet, so a concurrent Create never
// overwrites another migration.
func writeNewFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}

	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}

	return f.Close()
}
