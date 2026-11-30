package console_test

// =============================================================================
// TEST CASE OVERVIEW
// =============================================================================
//
// File: terminal_test.go
// Purpose: Verify interactive terminal prompts, confirmations, selections, and styled output decorations.
// Type: Unit
//
// Test functions: 8
// Total scenarios: 20
//
// #   Test Case                                         Scenario                               Expected Result
// 1   TestTerminal_Prompt_ReturnsInputOrDefault         User supplies input                    Returns supplied input
// 2   TestTerminal_Prompt_ReturnsInputOrDefault         Empty input with default               Returns default value
// 3   TestTerminal_Prompt_ReturnsInputOrDefault         Empty input without default            Returns empty string
// 4   TestTerminal_Password_ReadsSecret                 User supplies password                 Returns password
// 5   TestTerminal_Password_ReadsSecret                 Empty input with default               Returns default password
// 6   TestTerminal_Confirm_ParsesYesNo                  Input "y"                              Returns true
// 7   TestTerminal_Confirm_ParsesYesNo                  Input "yes"                            Returns true
// 8   TestTerminal_Confirm_ParsesYesNo                  Input "n"                              Returns false
// 9   TestTerminal_Confirm_ParsesYesNo                  Empty input with defaultYes=true       Returns true
// 10  TestTerminal_Confirm_ParsesYesNo                  Empty input with defaultYes=false      Returns false
// 11  TestTerminal_Select_PicksOption                   Valid exact option                     Returns matching option
// 12  TestTerminal_Select_PicksOption                   Case-insensitive match                 Returns canonical option
// 13  TestTerminal_Select_PicksOption                   Empty input with default               Returns default option
// 14  TestTerminal_Select_RetriesOnInvalidOption        Invalid choice then valid choice       Logs error and returns valid option
// 15  TestTerminal_StatusMessages_FormatsOutputs        No color enabled                       Plain prefix tags ([OK], >, [!], [X])
// 16  TestTerminal_StatusMessages_FormatsOutputs        Color enabled                          ANSI colored icons
// 17  TestTerminal_Decorations_RendersBorders           Section divider (plain and colored)    Formatted header lines
// 18  TestTerminal_Decorations_RendersBorders           Box container (plain and colored)      Border box with title and content
// 19  TestTerminal_SetDefault_RoutesPackageHelpers      Custom terminal set as default         Package-level helpers write to custom terminal
// 20  TestTerminal_SetDefault_IgnoresNil                Pass nil to SetDefault                 Default terminal remains unchanged
//
// =============================================================================

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jun-develop/junkit/console"
)

func TestTerminal_Prompt_ReturnsInputOrDefault(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		question     string
		defaultValue string
		want         string
	}{
		{
			name:         "user supplies input",
			input:        "custom-app\n",
			question:     "App name",
			defaultValue: "default-app",
			want:         "custom-app",
		},
		{
			name:         "empty input with default",
			input:        "\n",
			question:     "App name",
			defaultValue: "default-app",
			want:         "default-app",
		},
		{
			name:         "empty input without default",
			input:        "\n",
			question:     "App name",
			defaultValue: "",
			want:         "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			term := console.New(
				console.WithInput(strings.NewReader(tt.input)),
				console.WithOutput(&out),
				console.WithColor(false),
			)

			got, err := term.Prompt(tt.question, tt.defaultValue)
			if err != nil {
				t.Fatalf("Prompt(%q, %q) unexpected error = %v", tt.question, tt.defaultValue, err)
			}
			if got != tt.want {
				t.Fatalf("Prompt(%q, %q) = %q, want %q", tt.question, tt.defaultValue, got, tt.want)
			}
		})
	}
}

func TestTerminal_Password_ReadsSecret(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		question     string
		defaultValue string
		want         string
	}{
		{
			name:         "user supplies password",
			input:        "secret123\n",
			question:     "Database password",
			defaultValue: "fallback",
			want:         "secret123",
		},
		{
			name:         "empty input with default",
			input:        "\n",
			question:     "Database password",
			defaultValue: "fallback",
			want:         "fallback",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			term := console.New(
				console.WithInput(strings.NewReader(tt.input)),
				console.WithOutput(&out),
				console.WithColor(false),
			)

			got, err := term.Password(tt.question, tt.defaultValue)
			if err != nil {
				t.Fatalf("Password(%q, %q) unexpected error = %v", tt.question, tt.defaultValue, err)
			}
			if got != tt.want {
				t.Fatalf("Password(%q, %q) = %q, want %q", tt.question, tt.defaultValue, got, tt.want)
			}
		})
	}
}

func TestTerminal_Confirm_ParsesYesNo(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		defaultYes bool
		want       bool
	}{
		{name: "input y", input: "y\n", defaultYes: false, want: true},
		{name: "input yes", input: "yes\n", defaultYes: false, want: true},
		{name: "input n", input: "n\n", defaultYes: true, want: false},
		{name: "empty input with defaultYes=true", input: "\n", defaultYes: true, want: true},
		{name: "empty input with defaultYes=false", input: "\n", defaultYes: false, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			term := console.New(
				console.WithInput(strings.NewReader(tt.input)),
				console.WithOutput(&out),
				console.WithColor(false),
			)

			got, err := term.Confirm("Proceed?", tt.defaultYes)
			if err != nil {
				t.Fatalf("Confirm(Proceed?, %v) unexpected error = %v", tt.defaultYes, err)
			}
			if got != tt.want {
				t.Fatalf("Confirm(Proceed?, %v) = %v, want %v", tt.defaultYes, got, tt.want)
			}
		})
	}
}

func TestTerminal_Select_PicksOption(t *testing.T) {
	options := []string{"development", "staging", "production"}

	tests := []struct {
		name          string
		input         string
		defaultOption string
		want          string
	}{
		{
			name:          "valid exact option",
			input:         "staging\n",
			defaultOption: "development",
			want:          "staging",
		},
		{
			name:          "case-insensitive match",
			input:         "PRODUCTION\n",
			defaultOption: "development",
			want:          "production",
		},
		{
			name:          "empty input with default",
			input:         "\n",
			defaultOption: "development",
			want:          "development",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			term := console.New(
				console.WithInput(strings.NewReader(tt.input)),
				console.WithOutput(&out),
				console.WithErrorOutput(&errOut),
				console.WithColor(false),
			)

			got, err := term.Select("Select environment", options, tt.defaultOption)
			if err != nil {
				t.Fatalf("Select() unexpected error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("Select() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTerminal_Select_RetriesOnInvalidOption(t *testing.T) {
	options := []string{"postgres", "mysql"}
	input := "oracle\npostgres\n"

	var out, errOut bytes.Buffer
	term := console.New(
		console.WithInput(strings.NewReader(input)),
		console.WithOutput(&out),
		console.WithErrorOutput(&errOut),
		console.WithColor(false),
	)

	got, err := term.Select("Database", options, "postgres")
	if err != nil {
		t.Fatalf("Select() unexpected error = %v", err)
	}
	if got != "postgres" {
		t.Fatalf("Select() = %q, want %q", got, "postgres")
	}

	if !strings.Contains(errOut.String(), "Invalid option \"oracle\"") {
		t.Fatalf("errOut = %q, want error message about invalid option", errOut.String())
	}
}

func TestTerminal_StatusMessages_FormatsOutputs(t *testing.T) {
	t.Run("no color enabled", func(t *testing.T) {
		var out, errOut bytes.Buffer
		term := console.New(
			console.WithOutput(&out),
			console.WithErrorOutput(&errOut),
			console.WithColor(false),
		)

		term.Success("operation %s", "ok")
		term.Info("processing item %d", 1)
		term.Warn("disk space is %s", "low")
		term.Error("connection %s", "lost")

		stdoutStr := out.String()
		stderrStr := errOut.String()

		if !strings.Contains(stdoutStr, "[OK] operation ok\n") {
			t.Fatalf("stdout = %q, want plain success icon", stdoutStr)
		}
		if !strings.Contains(stdoutStr, "> processing item 1\n") {
			t.Fatalf("stdout = %q, want plain info icon", stdoutStr)
		}
		if !strings.Contains(stderrStr, "[!] disk space is low\n") {
			t.Fatalf("stderr = %q, want plain warn icon", stderrStr)
		}
		if !strings.Contains(stderrStr, "[X] connection lost\n") {
			t.Fatalf("stderr = %q, want plain error icon", stderrStr)
		}
	})

	t.Run("color enabled", func(t *testing.T) {
		var out, errOut bytes.Buffer
		term := console.New(
			console.WithOutput(&out),
			console.WithErrorOutput(&errOut),
			console.WithColor(true),
		)

		term.Success("green message")
		term.Info("cyan message")
		term.Warn("yellow message")
		term.Error("red message")

		stdoutStr := out.String()
		stderrStr := errOut.String()

		if !strings.Contains(stdoutStr, "\033[32m✔\033[0m") {
			t.Fatalf("stdout = %q, want colored checkmark", stdoutStr)
		}
		if !strings.Contains(stdoutStr, "\033[36m›\033[0m") {
			t.Fatalf("stdout = %q, want colored arrow", stdoutStr)
		}
		if !strings.Contains(stderrStr, "\033[33m⚠\033[0m") {
			t.Fatalf("stderr = %q, want colored warning icon", stderrStr)
		}
		if !strings.Contains(stderrStr, "\033[31m✖\033[0m") {
			t.Fatalf("stderr = %q, want colored cross icon", stderrStr)
		}
	})
}

func TestTerminal_Decorations_RendersBorders(t *testing.T) {
	t.Run("section divider", func(t *testing.T) {
		var plainOut, colorOut bytes.Buffer

		plainTerm := console.New(console.WithOutput(&plainOut), console.WithColor(false))
		plainTerm.Section("Database")

		if !strings.Contains(plainOut.String(), "-- Database --") {
			t.Fatalf("plain section output = %q, want plain header", plainOut.String())
		}

		colorTerm := console.New(console.WithOutput(&colorOut), console.WithColor(true))
		colorTerm.Section("Database")

		if !strings.Contains(colorOut.String(), "── Database ") {
			t.Fatalf("color section output = %q, want unicode divider", colorOut.String())
		}
	})

	t.Run("box container", func(t *testing.T) {
		var plainOut, colorOut bytes.Buffer

		plainTerm := console.New(console.WithOutput(&plainOut), console.WithColor(false))
		plainTerm.Box("APP CONFIG", []string{"Port: 8080", "Env: prod"})

		plainStr := plainOut.String()
		if !strings.Contains(plainStr, "APP CONFIG") || !strings.Contains(plainStr, "Port: 8080") {
			t.Fatalf("plain box output = %q, missing content", plainStr)
		}

		colorTerm := console.New(console.WithOutput(&colorOut), console.WithColor(true))
		colorTerm.Box("APP CONFIG", []string{"Port: 8080", "Env: prod"})

		colorStr := colorOut.String()
		if !strings.Contains(colorStr, "\033[36m") {
			t.Fatalf("color box output = %q, want cyan escape code", colorStr)
		}
	})
}

func TestTerminal_SetDefault_RoutesPackageHelpers(t *testing.T) {
	orig := console.Default()
	defer console.SetDefault(orig)

	var out, errOut bytes.Buffer
	customTerm := console.New(
		console.WithInput(strings.NewReader("jungo-app\n")),
		console.WithOutput(&out),
		console.WithErrorOutput(&errOut),
		console.WithColor(false),
	)

	console.SetDefault(customTerm)

	if got := console.Default(); got != customTerm {
		t.Fatalf("Default() = %v, want %v", got, customTerm)
	}

	ans, err := console.Prompt("Project name", "default")
	if err != nil {
		t.Fatalf("console.Prompt error = %v", err)
	}
	if ans != "jungo-app" {
		t.Fatalf("console.Prompt = %q, want 'jungo-app'", ans)
	}

	console.Success("setup complete")
	if !strings.Contains(out.String(), "[OK] setup complete") {
		t.Fatalf("custom terminal out = %q, want routed success message", out.String())
	}
}

func TestTerminal_SetDefault_IgnoresNil(t *testing.T) {
	orig := console.Default()
	defer console.SetDefault(orig)

	console.SetDefault(nil)

	if got := console.Default(); got != orig {
		t.Fatalf("SetDefault(nil) modified default terminal: got %v, want %v", got, orig)
	}
}
