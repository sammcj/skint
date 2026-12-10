// Package ui provides simple CLI output components (colours, confirmations, spinners).
// It uses fatih/color for terminal colour output, which is separate from lipgloss
// used in the TUI package. fatih/color is suited for streaming CLI output (Printf-style),
// while lipgloss is designed for Bubble Tea's immediate-mode rendering.
package ui

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/sammcj/skint/internal/config"
)

// ColorScheme holds the color configuration
type ColorScheme struct {
	Enabled bool

	// Colors
	Red     *color.Color
	Green   *color.Color
	Yellow  *color.Color
	Blue    *color.Color
	Cyan    *color.Color
	Magenta *color.Color
	White   *color.Color
	Black   *color.Color

	// Styles
	Bold *color.Color
	Dim  *color.Color
}

// Symbols holds the symbol characters
type Symbols struct {
	OK       string
	Error    string
	Warning  string
	Info     string
	Arrow    string
	Check    string
	Uncheck  string
	Bullet   string
	Ellipsis string
	Spinner  []string
	BoxTL    string
	BoxTR    string
	BoxBL    string
	BoxBR    string
	BoxH     string
	BoxV     string
}

var (
	// Colors is the global color scheme.
	// Initialised with safe defaults so callers don't panic if Init() hasn't run.
	Colors = &ColorScheme{
		Red: color.New(), Green: color.New(), Yellow: color.New(),
		Blue: color.New(), Cyan: color.New(), Magenta: color.New(),
		White: color.New(), Black: color.New(), Bold: color.New(), Dim: color.New(),
	}
	// Sym is the global symbols.
	// Initialised with ASCII fallbacks so callers don't panic if Init() hasn't run.
	Sym = &Symbols{
		OK: "[OK]", Error: "[X]", Warning: "[!]", Info: ">",
		Arrow: "->", Check: "[x]", Uncheck: "[ ]", Bullet: "*",
		Ellipsis: "...", Spinner: []string{"-", "\\", "|", "/"},
		BoxTL: "+", BoxTR: "+", BoxBL: "+", BoxBR: "+", BoxH: "-", BoxV: "|",
	}
)

// Init initializes the UI with the given config
func Init(cfg *config.Config) {
	// Check if colors should be enabled
	enabled := cfg.ColorEnabled && os.Getenv("NO_COLOR") == "" && cfg.OutputFormat == config.FormatHuman

	Colors = &ColorScheme{
		Enabled: enabled,
	}

	if enabled {
		Colors.Red = color.New(color.FgRed)
		Colors.Green = color.New(color.FgGreen)
		Colors.Yellow = color.New(color.FgYellow)
		Colors.Blue = color.New(color.FgBlue)
		Colors.Cyan = color.New(color.FgCyan)
		Colors.Magenta = color.New(color.FgMagenta)
		Colors.White = color.New(color.FgWhite)
		Colors.Black = color.New(color.FgBlack)
		Colors.Bold = color.New(color.Bold)
		Colors.Dim = color.New(color.Faint)
	} else {
		// No-op colors
		Colors.Red = color.New()
		Colors.Green = color.New()
		Colors.Yellow = color.New()
		Colors.Blue = color.New()
		Colors.Cyan = color.New()
		Colors.Magenta = color.New()
		Colors.White = color.New()
		Colors.Black = color.New()
		Colors.Bold = color.New()
		Colors.Dim = color.New()
	}

	// Determine symbols based on terminal capabilities
	useUnicode := enabled && os.Getenv("TERM") != "dumb"

	if useUnicode {
		Sym = &Symbols{
			OK:       "✓",
			Error:    "✗",
			Warning:  "⚠",
			Info:     "→",
			Arrow:    "→",
			Check:    "✓",
			Uncheck:  "○",
			Bullet:   "•",
			Ellipsis: "…",
			Spinner:  []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
			BoxTL:    "╭",
			BoxTR:    "╮",
			BoxBL:    "╰",
			BoxBR:    "╯",
			BoxH:     "─",
			BoxV:     "│",
		}
	} else {
		Sym = &Symbols{
			OK:       "[OK]",
			Error:    "[X]",
			Warning:  "[!]",
			Info:     ">",
			Arrow:    "->",
			Check:    "[x]",
			Uncheck:  "[ ]",
			Bullet:   "*",
			Ellipsis: "...",
			Spinner:  []string{"-", "\\", "|", "/"},
			BoxTL:    "+",
			BoxTR:    "+",
			BoxBL:    "+",
			BoxBR:    "+",
			BoxH:     "-",
			BoxV:     "|",
		}
	}
}

// Print functions for common use cases

// Success prints a success message to stderr
func Success(format string, a ...interface{}) {
	if Colors.Enabled {
		Colors.Green.Fprintf(os.Stderr, "%s ", Sym.OK)
	}
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Error prints an error message
func Error(format string, a ...interface{}) {
	if Colors.Enabled {
		Colors.Red.Fprintf(os.Stderr, "%s ", Sym.Error)
	}
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Warning prints a warning message
func Warning(format string, a ...interface{}) {
	if Colors.Enabled {
		Colors.Yellow.Fprintf(os.Stderr, "%s ", Sym.Warning)
	}
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Info prints an info message to stderr
func Info(format string, a ...interface{}) {
	if Colors.Enabled {
		Colors.Blue.Fprintf(os.Stderr, "%s ", Sym.Info)
	}
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Log prints a simple log message to stderr
func Log(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Dim prints dimmed text to stderr
func Dim(format string, a ...interface{}) {
	if Colors.Enabled {
		Colors.Dim.Fprintf(os.Stderr, format, a...)
	} else {
		fmt.Fprintf(os.Stderr, format, a...)
	}
}

// DimString returns dimmed text as a string
func DimString(text string) string {
	if Colors.Enabled {
		return Colors.Dim.Sprint(text)
	}
	return text
}

// Bold returns bold text
func Bold(text string) string {
	if Colors.Enabled {
		return Colors.Bold.Sprint(text)
	}
	return text
}

// Cyan returns cyan text
func Cyan(text string) string {
	if Colors.Enabled {
		return Colors.Cyan.Sprint(text)
	}
	return text
}

// Green returns green text
func Green(text string) string {
	if Colors.Enabled {
		return Colors.Green.Sprint(text)
	}
	return text
}

// Yellow returns yellow text
func Yellow(text string) string {
	if Colors.Enabled {
		return Colors.Yellow.Sprint(text)
	}
	return text
}

// Red returns red text
func Red(text string) string {
	if Colors.Enabled {
		return Colors.Red.Sprint(text)
	}
	return text
}

// Magenta returns magenta text
func Magenta(text string) string {
	if Colors.Enabled {
		return Colors.Magenta.Sprint(text)
	}
	return text
}
