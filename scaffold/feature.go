// Package scaffold provides code generation and Fx module registration utilities.
package scaffold

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/jun-develop/junkit/console"
	"github.com/jun-develop/junkit/stringx"
)

// FeatureData holds derived name forms for scaffold templates.
type FeatureData struct {
	Name         string
	Pascal       string
	Camel        string
	Plural       string
	PascalPlural string
	Table        string
	TableUpper   string
	NameWords    string
	PluralWords  string
	PluralTitle  string
	Model        string
	Module       string
}

// NewFeatureData derives name forms (PascalCase, camelCase, table) from a feature name.
//
// Example for NewFeatureData("order_item", "jungo", ""):
//
//	| Field        | Value       | Description                                 |
//	|--------------|-------------|---------------------------------------------|
//	| Name         | order_item  | Feature name as given, in snake_case        |
//	| Pascal       | OrderItem   | Name converted to PascalCase                |
//	| Camel        | orderItem   | Name converted to camelCase                 |
//	| Plural       | order_items | Name pluralized (URL path segment)          |
//	| PascalPlural | OrderItems  | Plural converted to PascalCase              |
//	| Table        | order_items | Target database table                       |
//	| TableUpper   | ORDER_ITEMS | Table in UPPER_CASE                         |
//	| NameWords    | Order item  | Name with spaces, first letter capitalized  |
//	| PluralWords  | order items | Plural with spaces                          |
//	| PluralTitle  | Order items | PluralWords with first letter capitalized   |
//	| Model        | OrderItem   | sqlc model struct: singularized, PascalCase |
//	| Module       | jungo       | Target project's Go module path             |
func NewFeatureData(name, module, table string) FeatureData {
	plural := pluralize(name)
	if table == "" {
		table = plural
	}

	nameWords := strings.ReplaceAll(name, "_", " ")
	pluralWords := strings.ReplaceAll(plural, "_", " ")

	return FeatureData{
		Name:         name,
		Pascal:       stringx.ToPascal(name),
		Camel:        stringx.ToCamel(name),
		Plural:       plural,
		PascalPlural: stringx.ToPascal(plural),
		Table:        table,
		TableUpper:   strings.ToUpper(table),
		NameWords:    stringx.UpperFirst(nameWords),
		PluralWords:  pluralWords,
		PluralTitle:  stringx.UpperFirst(pluralWords),
		Model:        stringx.ToPascal(singularize(table)),
		Module:       module,
	}
}

// pluralize applies regular English plural rules (e.g. "box" -> "boxes", "category" -> "categories").
func pluralize(s string) string {
	switch {
	case len(s) > 1 && strings.HasSuffix(s, "y") && !strings.ContainsAny(s[len(s)-2:len(s)-1], "aeiou"):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "z"),
		strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	default:
		return s + "s"
	}
}

// singularize converts a table name to singular for model structs (e.g. "boxes" -> "box").
func singularize(s string) string {
	for _, suffix := range []string{"buses", "aliases", "statuses", "xes", "ches", "sses", "shes"} {
		if strings.HasSuffix(s, suffix) {
			return s[:len(s)-2]
		}
	}

	switch {
	case len(s) > 3 && strings.HasSuffix(s, "ies") && !strings.ContainsAny(s[len(s)-4:len(s)-3], "aeiouy"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "ss"):
		return s
	case strings.HasSuffix(s, "s"):
		return s[:len(s)-1]
	default:
		return s
	}
}

// File represents a single output template file.
type File struct {
	Path     string
	Template string
}

// GenerateOptions configures feature code generation.
type GenerateOptions struct {
	// Data is passed to every entry in Files.
	Data FeatureData

	// Files are the templated files to create.
	Files []File

	// FxFile is the path to the Fx composition root file (e.g. "internal/app/fx.go").
	FxFile string

	// ImportPath is the Go import path added to FxFile's import block.
	ImportPath string

	// Marker is the comment line in FxFile after which ModuleLine is inserted.
	Marker string

	// ModuleLine is the option-list line inserted into FxFile (e.g. "product.Module,").
	ModuleLine string
}

// GenerateFeature renders template files and registers the module in the Fx composition root.
// Flow:
//  1. Check if all files already exist. If so, return error and skip generation.
//  2. Render all templates.
//  3. Write all files, if any file creation fails, remove all created files and return error.
//  4. Run gofmt on all files.
//  5. Add import to FxFile.
//  6. Add module line to FxFile.
//  7. Run gofmt on FxFile.
func GenerateFeature(cfg GenerateOptions) error {
	for _, f := range cfg.Files {
		if _, err := os.Stat(f.Path); err == nil {
			return fmt.Errorf("scaffold: %s already exists — refusing to overwrite", f.Path)
		}
	}

	rendered := make([][]byte, len(cfg.Files))
	for i, f := range cfg.Files {
		out, err := renderTemplate(f, cfg.Data)
		if err != nil {
			return fmt.Errorf("scaffold: %w", err)
		}

		rendered[i] = out
	}

	for i, f := range cfg.Files {
		if err := writeFile(f.Path, rendered[i]); err != nil {
			for _, written := range cfg.Files[:i] {
				_ = os.Remove(written.Path)
			}

			return fmt.Errorf("scaffold: %w", err)
		}

		console.Successf("Created %s", f.Path)
	}

	if err := gofmtPaths(pathsOf(cfg.Files)...); err != nil {
		console.Warnf("gofmt: %v", err)
	}

	console.Stepf("→", "Registering %s in %s", cfg.ImportPath, cfg.FxFile)
	if err := insertImportLine(cfg.FxFile, cfg.ImportPath, cfg.Data.Module); err != nil {
		return fmt.Errorf("scaffold: add import: %w", err)
	}

	if err := insertAfterMarker(cfg.FxFile, cfg.Marker, "\t\t"+cfg.ModuleLine); err != nil {
		return fmt.Errorf("scaffold: add module line: %w", err)
	}

	if err := gofmtPaths(cfg.FxFile); err != nil {
		console.Warnf("gofmt %s: %v", cfg.FxFile, err)
	}

	console.Successf("Registered in %s", cfg.FxFile)

	return nil
}

var (
	overviewHeader = regexp.MustCompile(`^//\s+#\s{2,}Test Case\s`)
	overviewRow    = regexp.MustCompile(`^//\s+\d+\s{2,}\S`)
	columnGap      = regexp.MustCompile(`\s{2,}`)

	templateFuncs = template.FuncMap{
		"backtick": func() string { return "`" },
		"tag":      func(s string) string { return "`" + s + "`" },
		"toPascal": stringx.ToPascal,
		"toCamel":  stringx.ToCamel,
		"toSnake":  stringx.ToSnake,
		"upper":    strings.ToUpper,
		"lower":    strings.ToLower,
	}
)

// alignOverview aligns the columns of a test file's Test Case Overview table.
func alignOverview(content []byte) []byte {
	text := string(content)
	lines := strings.Split(text, "\n")
	start := slices.IndexFunc(lines, overviewHeader.MatchString)
	if start < 0 {
		return content
	}

	end := start + 1
	for end < len(lines) && overviewRow.MatchString(lines[end]) {
		end++
	}

	rows := make([][]string, 0, end-start)
	widths := make([]int, 3)
	for _, line := range lines[start:end] {
		cols := columnGap.Split(strings.TrimSpace(strings.TrimPrefix(line, "//")), 4)
		if len(cols) != 4 {
			return content
		}

		for i := range widths {
			widths[i] = max(widths[i], len(cols[i]))
		}

		rows = append(rows, cols)
	}

	for i, cols := range rows {
		lines[start+i] = fmt.Sprintf("// %-*s  %-*s  %-*s  %s",
			widths[0], cols[0], widths[1], cols[1], widths[2], cols[2], cols[3])
	}

	return []byte(strings.Join(lines, "\n"))
}

// renderTemplate renders f's template with data.
func renderTemplate(f File, data FeatureData) ([]byte, error) {
	tmpl, err := template.New(f.Path).Funcs(templateFuncs).Parse(f.Template)
	if err != nil {
		return nil, fmt.Errorf("parse template for %s: %w", f.Path, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", f.Path, err)
	}

	out := buf.Bytes()
	if bytes.Contains(out, []byte("@@")) {
		out = bytes.ReplaceAll(out, []byte("@@"), []byte("`"))
	}

	if strings.HasSuffix(f.Path, "_test.go") {
		out = alignOverview(out)
	}

	return out, nil
}

// writeFile writes content to path, creating parent directories.
func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}

	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}

	return nil
}

// pathsOf returns the output path of each file.
func pathsOf(files []File) []string {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}

	return paths
}

// gofmtPaths runs gofmt -w on the .go files among paths.
func gofmtPaths(paths ...string) error {
	goFiles := make([]string, 0, len(paths))
	for _, p := range paths {
		if strings.HasSuffix(p, ".go") {
			goFiles = append(goFiles, p)
		}
	}

	if len(goFiles) == 0 {
		return nil
	}

	return exec.Command("gofmt", append([]string{"-w"}, goFiles...)...).Run()
}
