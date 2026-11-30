package console

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// Terminal manages interactive terminal I/O, prompts, styling, and decorations.
type Terminal struct {
	mu        sync.Mutex
	in        io.Reader
	bufReader *bufio.Reader
	out       io.Writer
	err       io.Writer
	isTTY     bool
	useColors bool

	// ANSI color codes
	Cyan   string
	Green  string
	Yellow string
	Red    string
	Bold   string
	Dim    string
	Reset  string

	// Universal icons
	IconCheck    string
	IconWarn     string
	IconCross    string
	IconArrow    string
	IconQuestion string
}

// Option configures a Terminal instance.
type Option func(*Terminal)

// WithInput sets the input reader (default: os.Stdin).
func WithInput(r io.Reader) Option {
	return func(t *Terminal) {
		t.in = r
		t.bufReader = bufio.NewReader(r)
	}
}

// WithOutput sets the standard output writer (default: os.Stdout).
func WithOutput(w io.Writer) Option {
	return func(t *Terminal) {
		t.out = w
	}
}

// WithErrorOutput sets the error output writer (default: os.Stderr).
func WithErrorOutput(w io.Writer) Option {
	return func(t *Terminal) {
		t.err = w
	}
}

// WithColor explicitly enables or disables colorized output.
func WithColor(enabled bool) Option {
	return func(t *Terminal) {
		t.useColors = enabled
		t.initColors()
	}
}

// isCharDevice reports whether f is a character device (terminal).
func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	stat, err := f.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}

// New creates a new customized Terminal.
func New(opts ...Option) *Terminal {
	t := &Terminal{
		in:        os.Stdin,
		bufReader: bufio.NewReader(os.Stdin),
		out:       os.Stdout,
		err:       os.Stderr,
	}

	if f, ok := t.out.(*os.File); ok {
		t.isTTY = isCharDevice(f)
	}

	noColor := os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
	t.useColors = t.isTTY && !noColor

	for _, opt := range opts {
		opt(t)
	}

	t.initColors()
	return t
}

func (t *Terminal) initColors() {
	if t.useColors {
		t.Cyan = "\033[36m"
		t.Green = "\033[32m"
		t.Yellow = "\033[33m"
		t.Red = "\033[31m"
		t.Bold = "\033[1m"
		t.Dim = "\033[2m"
		t.Reset = "\033[0m"

		t.IconCheck = "\033[32m✔\033[0m"
		t.IconWarn = "\033[33m⚠\033[0m"
		t.IconCross = "\033[31m✖\033[0m"
		t.IconArrow = "\033[36m›\033[0m"
		t.IconQuestion = "\033[36m?\033[0m"
	} else {
		t.Cyan = ""
		t.Green = ""
		t.Yellow = ""
		t.Red = ""
		t.Bold = ""
		t.Dim = ""
		t.Reset = ""

		t.IconCheck = "[OK]"
		t.IconWarn = "[!]"
		t.IconCross = "[X]"
		t.IconArrow = ">"
		t.IconQuestion = "?"
	}
}

// Success prints a green success message prefixed with a checkmark.
func (t *Terminal) Success(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.out, "%s %s\n", t.IconCheck, fmt.Sprintf(format, a...))
}

// Warn prints a yellow warning message prefixed with a warning icon.
func (t *Terminal) Warn(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.err, "%s %s\n", t.IconWarn, fmt.Sprintf(format, a...))
}

// Error prints a red error message to stderr prefixed with a cross.
func (t *Terminal) Error(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.err, "%s %s\n", t.IconCross, fmt.Sprintf(format, a...))
}

// Info prints a styled informational message prefixed with an arrow.
func (t *Terminal) Info(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.out, "%s %s\n", t.IconArrow, fmt.Sprintf(format, a...))
}

// Section prints a styled horizontal section divider.
func (t *Terminal) Section(title string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.useColors {
		repeatLen := 54 - len(title)
		if repeatLen < 2 {
			repeatLen = 2
		}
		fmt.Fprintf(t.out, "\n%s── %s %s\n", t.Dim, title, strings.Repeat("─", repeatLen)+t.Reset)
	} else {
		fmt.Fprintf(t.out, "\n-- %s --\n", title)
	}
}

// Box renders an aligned border box with title and content.
func (t *Terminal) Box(title string, lines []string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	boxWidth := 60
	for _, l := range lines {
		if len(l)+4 > boxWidth {
			boxWidth = len(l) + 4
		}
	}
	if len(title)+6 > boxWidth {
		boxWidth = len(title) + 6
	}

	hLine := strings.Repeat("─", boxWidth-2)
	topBorder := fmt.Sprintf("┌%s┐", hLine)
	bottomBorder := fmt.Sprintf("└%s┘", hLine)
	midBorder := fmt.Sprintf("├%s┤", hLine)

	padding := (boxWidth - 2 - len(title)) / 2
	rightPadding := boxWidth - 2 - len(title) - padding

	if t.useColors {
		fmt.Fprintf(t.out, "%s%s%s\n", t.Cyan, topBorder, t.Reset)
		fmt.Fprintf(t.out, "%s│%s%s%s%s%s│%s\n",
			t.Cyan, strings.Repeat(" ", padding), t.Bold, title, t.Reset, strings.Repeat(" ", rightPadding), t.Cyan)
		if len(lines) > 0 {
			fmt.Fprintf(t.out, "%s%s%s\n", t.Cyan, midBorder, t.Reset)
			for _, l := range lines {
				pad := boxWidth - 4 - len(l)
				if pad < 0 {
					pad = 0
				}
				fmt.Fprintf(t.out, "%s│%s  %s%s%s│%s\n",
					t.Cyan, t.Reset, l, strings.Repeat(" ", pad), t.Cyan, t.Reset)
			}
		}
		fmt.Fprintf(t.out, "%s%s%s\n", t.Cyan, bottomBorder, t.Reset)
	} else {
		fmt.Fprintf(t.out, "%s\n", topBorder)
		fmt.Fprintf(t.out, "│%s%s%s│\n", strings.Repeat(" ", padding), title, strings.Repeat(" ", rightPadding))
		if len(lines) > 0 {
			fmt.Fprintf(t.out, "%s\n", midBorder)
			for _, l := range lines {
				pad := boxWidth - 4 - len(l)
				if pad < 0 {
					pad = 0
				}
				fmt.Fprintf(t.out, "│  %s%s│\n", l, strings.Repeat(" ", pad))
			}
		}
		fmt.Fprintf(t.out, "%s\n", bottomBorder)
	}
}

// Prompt asks a question and returns the answer, or defaultValue if empty.
func (t *Terminal) Prompt(question, defaultValue string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if defaultValue != "" {
		fmt.Fprintf(t.out, "%s %s %s[%s]%s: ", t.IconQuestion, question, t.Dim, defaultValue, t.Reset)
	} else {
		fmt.Fprintf(t.out, "%s %s: ", t.IconQuestion, question)
	}

	line, err := t.bufReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	ans := strings.TrimSpace(line)
	if ans == "" {
		return defaultValue, nil
	}
	return ans, nil
}

// Password prompts for a secret without echoing characters.
func (t *Terminal) Password(question, defaultValue string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	promptText := fmt.Sprintf("%s %s", t.IconQuestion, question)
	if defaultValue != "" {
		promptText += fmt.Sprintf(" %s[%s]%s: ", t.Dim, defaultValue, t.Reset)
	} else {
		promptText += ": "
	}
	fmt.Fprint(t.out, promptText)

	// Try stty -echo on Unix when stdin is a terminal
	if f, ok := t.in.(*os.File); ok && isCharDevice(f) && runtime.GOOS != "windows" {
		cmdOff := exec.Command("stty", "-echo")
		cmdOff.Stdin = f
		_ = cmdOff.Run()

		defer func() {
			cmdOn := exec.Command("stty", "echo")
			cmdOn.Stdin = f
			_ = cmdOn.Run()
			fmt.Fprintln(t.out)
		}()

		line, err := t.bufReader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		ans := strings.TrimSpace(line)
		if ans == "" {
			return defaultValue, nil
		}
		return ans, nil
	}

	// Non-TTY / Windows fallback
	line, err := t.bufReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	ans := strings.TrimSpace(line)
	if ans == "" {
		return defaultValue, nil
	}
	return ans, nil
}

// Confirm asks a yes/no question and returns true for 'y'/'yes'.
func (t *Terminal) Confirm(question string, defaultYes bool) (bool, error) {
	hint := "y/N"
	if defaultYes {
		hint = "Y/n"
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	fmt.Fprintf(t.out, "%s %s %s[%s]%s: ", t.IconQuestion, question, t.Dim, hint, t.Reset)

	line, err := t.bufReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return defaultYes, err
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	if ans == "" {
		return defaultYes, nil
	}
	return strings.HasPrefix(ans, "y"), nil
}

// Select asks the user to choose an option from a list.
func (t *Terminal) Select(question string, options []string, defaultOption string) (string, error) {
	optStr := strings.Join(options, "/")
	for {
		ans, err := t.Prompt(fmt.Sprintf("%s (%s)", question, optStr), defaultOption)
		if err != nil {
			return "", err
		}
		ans = strings.TrimSpace(ans)
		for _, o := range options {
			if strings.EqualFold(o, ans) {
				return o, nil
			}
		}
		t.Error("Invalid option %q. Must be one of: %s", ans, optStr)
	}
}
