package scaffold

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/jun-develop/junkit/console"
)

// CommandOptions configures CLI command code generation and Fx registration.
type CommandOptions struct {
	// Pascal is the command name in PascalCase (e.g. "SyncOrders").
	Pascal string

	// Signature is the CLI command signature (e.g. "order:sync").
	Signature string

	// Package is the package declaration for the generated file ("commands" or "command").
	Package string

	// Template is the Go text/template string for the command file.
	Template string

	// FilePath is the destination path for the command file.
	FilePath string

	// ModuleFile is the Fx module file where the command will be registered.
	ModuleFile string

	// Marker is the comment line in ModuleFile after which the registration block is inserted (e.g. "// COMMANDS").
	Marker string

	// Imports are optional import paths to ensure are present in ModuleFile before registering.
	Imports []string

	// Module is the Go module name (e.g. "jungo") used to anchor imports.
	Module string

	// ConstructorPrefix is an optional prefix for the constructor (e.g. "command." for feature commands).
	ConstructorPrefix string
}

// GenerateCommand generates a CLI command file and registers it in the specified Fx module file.
// Flow:
//  1. Require marker in ModuleFile (if specified).
//  2. Check if FilePath already exists. If so, return error and skip generation.
//  3. Parse and render command template.
//  4. Write command file to FilePath.
//  5. Add imports to ModuleFile (if any).
//  6. Insert command registration block after marker in ModuleFile.
//  7. Run gofmt on FilePath and ModuleFile.
func GenerateCommand(cfg CommandOptions) error {
	if cfg.ModuleFile != "" && cfg.Marker != "" {
		if err := requireMarker(cfg.ModuleFile, cfg.Marker); err != nil {
			return err
		}
	}

	if _, err := os.Stat(cfg.FilePath); err == nil {
		return fmt.Errorf("scaffold: %s already exists — refusing to overwrite", cfg.FilePath)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.FilePath), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", cfg.FilePath, err)
	}

	tmpl, err := template.New(cfg.FilePath).Parse(cfg.Template)
	if err != nil {
		return fmt.Errorf("parse command template for %s: %w", cfg.FilePath, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, cfg); err != nil {
		return fmt.Errorf("render command %s: %w", cfg.FilePath, err)
	}

	if err := os.WriteFile(cfg.FilePath, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("create %s: %w", cfg.FilePath, err)
	}
	console.Successf("Created %s", cfg.FilePath)

	for _, imp := range cfg.Imports {
		if err := insertImportLine(cfg.ModuleFile, imp, cfg.Module); err != nil {
			return fmt.Errorf("import %s in %s: %w", imp, cfg.ModuleFile, err)
		}
	}

	constructor := fmt.Sprintf("%sNew%sCommand", cfg.ConstructorPrefix, cfg.Pascal)
	block := commandRegistrationBlock(constructor)
	if err := insertAfterMarker(cfg.ModuleFile, cfg.Marker, block...); err != nil {
		return fmt.Errorf("register command in %s: %w", cfg.ModuleFile, err)
	}

	if err := gofmtPaths(cfg.FilePath, cfg.ModuleFile); err != nil {
		console.Warnf("gofmt: %v", err)
	}

	return nil
}

func requireMarker(path, marker string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	if !strings.Contains(string(content), marker) {
		return fmt.Errorf("%s has no %q marker to register the command after; add it inside the module's options", path, marker)
	}

	return nil
}

func commandRegistrationBlock(constructorRef string) []string {
	return []string{
		"\t\tfx.Provide(",
		"\t\t\tfx.Annotate(",
		"\t\t\t\t" + constructorRef + ",",
		"\t\t\t\tfx.As(new(console.Command)),",
		"\t\t\t\tfx.ResultTags(`group:\"commands\"`),",
		"\t\t\t),",
		"\t\t),",
	}
}
