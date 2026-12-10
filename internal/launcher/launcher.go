package launcher

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/providers"
)

const defaultBanner = `     _    _       _
 ___| | _(_)_ __ | |_
/ __| |/ / | '_ \| __|
\__ \   <| | | | | |_
|___/_|\_\_|_| |_|\__|
`

// ShellQuote single-quotes s for safe use in a POSIX shell.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// Launcher handles spawning Claude with the correct environment
type Launcher struct {
	config  *config.Config
	dataDir string
}

// New creates a new launcher
func New(cfg *config.Config) (*Launcher, error) {
	dataDir, err := config.GetDataDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get data directory: %w", err)
	}

	return &Launcher{
		config:  cfg,
		dataDir: dataDir,
	}, nil
}

// Launch launches Claude with the specified provider
func (l *Launcher) Launch(provider providers.Provider, args []string) error {
	// Validate provider
	if err := provider.Validate(); err != nil {
		return fmt.Errorf("provider validation failed: %w", err)
	}

	// Check if claude command exists
	claudePath, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude command not found. Please install Claude Code: https://claude.ai/install.sh")
	}

	env := ProviderEnviron(os.Environ(), provider, EnvExtras(l.config))

	// Show banner if enabled and not disabled via env
	if !l.config.NoBanner { // already reflects SKINT_NO_BANNER
		l.showBanner(provider)
	}

	watched := slices.Concat(ConflictingEnvVars, slices.Collect(maps.Keys(provider.GetEnvVars())))
	for _, c := range SettingsEnvConflicts(ClaudeSettingsFiles(), watched) {
		fmt.Fprintf(os.Stderr, "warning: %s sets %s in its \"env\" block, which Claude Code applies over skint's value for %s\n",
			c.File, c.Var, provider.DisplayName())
	}

	// Launch Claude
	return l.exec(claudePath, args, env)
}

// showBanner displays the Skint banner
func (l *Launcher) showBanner(provider providers.Provider) {
	// Read banner file if it exists
	bannerFile := filepath.Join(l.dataDir, "banner")
	if data, err := os.ReadFile(bannerFile); err == nil {
		fmt.Fprint(os.Stderr, string(data))
	} else {
		fmt.Fprint(os.Stderr, defaultBanner)
	}

	fmt.Fprintf(os.Stderr, "    + %s\n\n", provider.DisplayName())
}

// exec executes Claude with the given environment
func (l *Launcher) exec(claudePath string, args []string, env []string) error {
	if runtime.GOOS == "windows" {
		// Windows doesn't support syscall.Exec, use exec.Command
		cmd := exec.Command(claudePath, args...)
		cmd.Env = env
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}

	// Unix: Use syscall.Exec to replace current process
	// This is important so signals are properly passed to Claude
	return syscall.Exec(claudePath, append([]string{"claude"}, args...), env)
}

// LaunchNative launches Claude with the user's own setup. Provider variables
// a previous `eval "$(skint env)"` exported are removed so they can't
// redirect the session (see NativeEnviron).
func (l *Launcher) LaunchNative(args []string) error {
	claudePath, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude command not found. Please install Claude Code: https://claude.ai/install.sh")
	}

	return l.exec(claudePath, args, NativeEnviron(os.Environ(), EnvExtras(l.config)))
}

// CheckClaude verifies that Claude CLI is installed
func CheckClaude() error {
	_, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude command not found. Please install Claude Code first:\n  curl -fsSL https://claude.ai/install.sh | bash")
	}
	return nil
}

// SettingsConflict is a Claude Code settings file whose env block sets a
// variable skint controls. Claude Code applies settings-file env over the
// process environment, so the file's value wins.
type SettingsConflict struct {
	File string
	Var  string
}

// ClaudeSettingsFiles returns the settings files whose env block Claude Code
// applies for a session started in the current directory.
func ClaudeSettingsFiles() []string {
	var files []string
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		files = append(files, filepath.Join(dir, "settings.json"))
	} else if home, err := os.UserHomeDir(); err == nil {
		files = append(files, filepath.Join(home, ".claude", "settings.json"))
	}
	if cwd, err := os.Getwd(); err == nil {
		files = append(files,
			filepath.Join(cwd, ".claude", "settings.json"),
			filepath.Join(cwd, ".claude", "settings.local.json"))
	}
	switch runtime.GOOS {
	case "darwin":
		files = append(files, "/Library/Application Support/ClaudeCode/managed-settings.json")
	case "linux":
		files = append(files, "/etc/claude-code/managed-settings.json")
	}
	return files
}

// SettingsEnvConflicts reports env entries in files that set any of vars.
// Missing or unparsable files are skipped: this is a best-effort warning.
func SettingsEnvConflicts(files []string, vars []string) []SettingsConflict {
	var conflicts []SettingsConflict
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var s struct {
			Env map[string]any `json:"env"`
		}
		if json.Unmarshal(data, &s) != nil {
			continue
		}
		for _, v := range slices.Compact(slices.Sorted(slices.Values(vars))) {
			if _, ok := s.Env[v]; ok {
				conflicts = append(conflicts, SettingsConflict{File: f, Var: v})
			}
		}
	}
	return conflicts
}

// ShellExports returns POSIX shell statements that clear every variable skint
// manages (plus extra) and export the provider's non-empty values, in a
// stable order.
func ShellExports(vars map[string]string, extra ...string) string {
	var b strings.Builder
	var unset []string
	for _, k := range slices.Concat(ConflictingEnvVars, extra, slices.Collect(maps.Keys(vars))) {
		if vars[k] == "" {
			unset = append(unset, k)
		}
	}
	slices.Sort(unset)
	for _, k := range slices.Compact(unset) {
		fmt.Fprintf(&b, "unset %s\n", k)
	}
	for _, k := range slices.Sorted(maps.Keys(vars)) {
		if vars[k] != "" {
			fmt.Fprintf(&b, "export %s=%s\n", k, ShellQuote(vars[k]))
		}
	}
	return b.String()
}

// GenerateScript writes a skint-<name> launcher script to binDir. The script
// embeds the provider's API key, so it is always left owner-only.
func GenerateScript(provider providers.Provider, binDir string) error {
	scriptPath := filepath.Join(binDir, "skint-"+provider.Name())

	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n# Generated by skint. Contains an API key: keep it private.\nset -euo pipefail\n\n")
	fmt.Fprintf(&b, "if [[ -z \"${SKINT_NO_BANNER:-}\" && -t 2 ]]; then\n  echo %s >&2\nfi\n\n",
		ShellQuote("skint + "+provider.DisplayName()))
	b.WriteString(ShellExports(ProviderVars(provider)))
	b.WriteString("\nexec claude \"$@\"\n")

	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("failed to create bin directory: %w", err)
	}
	if info, err := os.Lstat(scriptPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink - refusing to write for security", scriptPath)
	}
	if err := os.WriteFile(scriptPath, []byte(b.String()), 0700); err != nil {
		return fmt.Errorf("failed to write script: %w", err)
	}
	// WriteFile only applies the mode to new files; tighten an existing one.
	if err := os.Chmod(scriptPath, 0700); err != nil {
		return fmt.Errorf("failed to set script permissions: %w", err)
	}
	return nil
}
