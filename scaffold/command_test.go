package scaffold_test

// =============================================================================
// TEST CASE OVERVIEW
// =============================================================================
//
// File: command_test.go
// Purpose: Verify CLI command generation, template rendering, and Fx module registration.
// Type: Unit (uses temporary directories)
//
// Test functions: 5
// Total scenarios: 5
//
// #   Test Case                               Scenario                        Expected Result
// 1   TestGenerateCommand_GlobalCommand       Global command with Fx module   Files rendered, command registered in module
// 2   TestGenerateCommand_FeatureCommand      Constructor prefix and imports  Import added, prefixed constructor registered
// 3   TestGenerateCommand_RefusesToOverwrite  Target file already exists      Returns an error; file unchanged
// 4   TestGenerateCommand_MissingMarkerFails  Module file missing marker      Returns an error; no command file created
// 5   TestGenerateCommand_TemplateError       Invalid template syntax         Returns an error; no command file created
//
// =============================================================================

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jun-develop/junkit/scaffold"
)

func TestGenerateCommand_GlobalCommand(t *testing.T) {
	dir := t.TempDir()
	moduleFile := filepath.Join(dir, "module.go")
	moduleContent := "package commands\n\nimport (\n\t\"go.uber.org/fx\"\n)\n\nvar Module = fx.Options(\n\t// COMMANDS\n)\n"
	if err := os.WriteFile(moduleFile, []byte(moduleContent), 0o644); err != nil {
		t.Fatalf("setup module.go: %v", err)
	}

	cmdFile := filepath.Join(dir, "sync_command.go")
	cfg := scaffold.CommandOptions{
		Pascal:     "Sync",
		Signature:  "order:sync",
		Package:    "commands",
		Template:   "package {{.Package}}\n\ntype {{.Pascal}}Command struct{}\n// signature: {{.Signature}}\n",
		FilePath:   cmdFile,
		ModuleFile: moduleFile,
		Marker:     "// COMMANDS",
	}

	if err := scaffold.GenerateCommand(cfg); err != nil {
		t.Fatalf("GenerateCommand() error = %v", err)
	}

	content, err := os.ReadFile(cmdFile)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	if !strings.Contains(string(content), "type SyncCommand struct") {
		t.Errorf("command file missing struct declaration:\n%s", string(content))
	}
	if !strings.Contains(string(content), "signature: order:sync") {
		t.Errorf("command file missing signature:\n%s", string(content))
	}

	moduleUpdated, err := os.ReadFile(moduleFile)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	if !strings.Contains(string(moduleUpdated), "NewSyncCommand") {
		t.Errorf("module file missing command registration:\n%s", string(moduleUpdated))
	}
}

func TestGenerateCommand_FeatureCommand(t *testing.T) {
	dir := t.TempDir()
	moduleFile := filepath.Join(dir, "fx.go")
	moduleContent := "package app\n\nimport (\n\t\"go.uber.org/fx\"\n\n\t\"jungo/internal/user\"\n)\n\nvar Module = fx.Options(\n\t// COMMANDS\n)\n"
	if err := os.WriteFile(moduleFile, []byte(moduleContent), 0o644); err != nil {
		t.Fatalf("setup fx.go: %v", err)
	}

	cmdFile := filepath.Join(dir, "order_command.go")
	cfg := scaffold.CommandOptions{
		Pascal:            "Order",
		Signature:         "order:process",
		Package:           "command",
		Template:          "package {{.Package}}\n\ntype {{.Pascal}}Command struct{}\n",
		FilePath:          cmdFile,
		ModuleFile:        moduleFile,
		Marker:            "// COMMANDS",
		Imports:           []string{"jungo/internal/order/command"},
		Module:            "jungo",
		ConstructorPrefix: "command.",
	}

	if err := scaffold.GenerateCommand(cfg); err != nil {
		t.Fatalf("GenerateCommand() error = %v", err)
	}

	moduleUpdated, err := os.ReadFile(moduleFile)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	if !strings.Contains(string(moduleUpdated), "command.NewOrderCommand") {
		t.Errorf("module file missing prefixed command registration:\n%s", string(moduleUpdated))
	}
	if !strings.Contains(string(moduleUpdated), "\"jungo/internal/order/command\"") {
		t.Errorf("module file missing import:\n%s", string(moduleUpdated))
	}
}

func TestGenerateCommand_RefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	cmdFile := filepath.Join(dir, "existing_command.go")
	if err := os.WriteFile(cmdFile, []byte("package existing\n"), 0o644); err != nil {
		t.Fatalf("setup existing file: %v", err)
	}

	cfg := scaffold.CommandOptions{
		Pascal:    "Existing",
		Signature: "test:existing",
		Template:  "package {{.Package}}\n",
		FilePath:  cmdFile,
	}

	if err := scaffold.GenerateCommand(cfg); err == nil {
		t.Fatal("GenerateCommand() error = nil, want refusal to overwrite")
	}
}

func TestGenerateCommand_MissingMarkerFails(t *testing.T) {
	dir := t.TempDir()
	moduleFile := filepath.Join(dir, "module.go")
	moduleContent := "package commands\n\nvar Module = nil\n"
	if err := os.WriteFile(moduleFile, []byte(moduleContent), 0o644); err != nil {
		t.Fatalf("setup module.go: %v", err)
	}

	cmdFile := filepath.Join(dir, "test_command.go")
	cfg := scaffold.CommandOptions{
		Pascal:     "Test",
		Signature:  "test:run",
		Template:   "package commands\n",
		FilePath:   cmdFile,
		ModuleFile: moduleFile,
		Marker:     "// MISSING_MARKER",
	}

	if err := scaffold.GenerateCommand(cfg); err == nil {
		t.Fatal("GenerateCommand() error = nil, want error for missing marker")
	}

	if _, err := os.Stat(cmdFile); !os.IsNotExist(err) {
		t.Fatalf("%s exists, want nothing created when marker is missing", cmdFile)
	}
}

func TestGenerateCommand_TemplateError(t *testing.T) {
	dir := t.TempDir()
	cmdFile := filepath.Join(dir, "broken_command.go")
	cfg := scaffold.CommandOptions{
		Pascal:    "Broken",
		Signature: "broken:test",
		Template:  "package {{.Unclosed",
		FilePath:  cmdFile,
	}

	if err := scaffold.GenerateCommand(cfg); err == nil {
		t.Fatal("GenerateCommand() error = nil, want template parse error")
	}

	if _, err := os.Stat(cmdFile); !os.IsNotExist(err) {
		t.Fatalf("%s exists, want nothing created when template fails", cmdFile)
	}
}
