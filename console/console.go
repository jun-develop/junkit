// Package console prints colored status messages and provides interactive terminal UI for CLI tools.
package console

import (
	"fmt"
	"os"

	"github.com/jun-develop/junkit/stringx"
)

// ANSI escape codes used to style output.
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
)

var defaultTerminal = New()

// Default returns the package-level default Terminal instance.
func Default() *Terminal {
	return defaultTerminal
}

// SetDefault replaces the package-level default Terminal instance.
func SetDefault(t *Terminal) {
	if t != nil {
		defaultTerminal = t
	}
}

// Infof prints a cyan informational message to stdout.
//
// Usage:
//
//	console.Infof("starting migration for %s", dbName)
func Infof(format string, a ...any) {
	fmt.Printf(colorCyan+"⚡ "+stringx.UpperFirst(format)+colorReset+"\n", a...)
}

// Successf prints a green success message to stdout.
//
// Usage:
//
//	console.Successf("migration applied successfully")
func Successf(format string, a ...any) {
	fmt.Printf(colorGreen+" ✅ "+stringx.UpperFirst(format)+colorReset+"\n", a...)
}

// Warnf prints a yellow warning message to stdout prefixed with "Warning:".
//
// Usage:
//
//	console.Warnf("no .env file found, using defaults")
func Warnf(format string, a ...any) {
	fmt.Printf(colorYellow+"⚠️  Warning: "+stringx.LowerFirst(format)+colorReset+"\n", a...)
}

// Fatalf prints a red error message to stdout prefixed with "Error:" and exits with code 1.
//
// Usage:
//
//	console.Fatalf("failed to connect to database: %v", err)
func Fatalf(format string, a ...any) {
	fmt.Printf(colorRed+"⛔ Error: "+stringx.LowerFirst(format)+colorReset+"\n", a...)
	os.Exit(1)
}

// Stepf prints a bold message prefixed with an icon.
//
// Usage:
//
//	console.Stepf("🏗️", "generating handler for %s", featureName)
func Stepf(icon, format string, a ...any) {
	fmt.Printf(colorBold+icon+" "+stringx.UpperFirst(format)+colorReset+"\n", a...)
}

// Success prints a modern green success message using the default terminal.
func Success(format string, a ...any) {
	defaultTerminal.Success(format, a...)
}

// Warn prints a modern yellow warning message using the default terminal.
func Warn(format string, a ...any) {
	defaultTerminal.Warn(format, a...)
}

// Error prints a modern red error message to stderr using the default terminal.
func Error(format string, a ...any) {
	defaultTerminal.Error(format, a...)
}

// Info prints a modern cyan arrow info message using the default terminal.
func Info(format string, a ...any) {
	defaultTerminal.Info(format, a...)
}

// Section prints a horizontal divider with a title using the default terminal.
func Section(title string) {
	defaultTerminal.Section(title)
}

// Box renders an aligned border box with title and content lines using the default terminal.
func Box(title string, lines []string) {
	defaultTerminal.Box(title, lines)
}

// Prompt asks an interactive question using the default terminal.
func Prompt(question, defaultValue string) (string, error) {
	return defaultTerminal.Prompt(question, defaultValue)
}

// Password prompts for a hidden secret using the default terminal.
func Password(question, defaultValue string) (string, error) {
	return defaultTerminal.Password(question, defaultValue)
}

// Confirm asks a yes/no question using the default terminal.
func Confirm(question string, defaultYes bool) (bool, error) {
	return defaultTerminal.Confirm(question, defaultYes)
}

// Select prompts the user to choose an option from a list using the default terminal.
func Select(question string, options []string, defaultOption string) (string, error) {
	return defaultTerminal.Select(question, options, defaultOption)
}
