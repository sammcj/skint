package commands

import (
	"context"
	"fmt"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/secrets"
	"github.com/sammcj/skint/internal/tui"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// RootCmd is the root command
type RootCmd struct {
	*cobra.Command
}

// NewRootCmd creates the root command
func NewRootCmd(version string) *RootCmd {
	var resumeSession string
	var continueSession bool

	cc := &CmdContext{}

	root := &cobra.Command{
		Use:   "skint",
		Short: "Multi-provider launcher for Claude Code",
		Long: `Skint - One CLI to switch between Claude Code providers instantly.

Skint makes it easy to use Claude Code with different LLM providers
like Z.AI, MiniMax, Kimi, DeepSeek, OpenRouter, and local models via
Ollama, LM Studio, or llama.cpp.`,
		Version: version,
		// main prints the error once; usage text would bury it.
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Ensure context is set before initialize runs
			cmd.SetContext(context.WithValue(cmd.Context(), ctxKey, cc))

			// Build passthrough args for claude (reset first to avoid accumulation)
			cc.ClaudeExtraArgs = nil
			if resumeSession != "" {
				cc.ClaudeExtraArgs = append(cc.ClaudeExtraArgs, "--resume", resumeSession)
			}
			if continueSession {
				cc.ClaudeExtraArgs = append(cc.ClaudeExtraArgs, "--continue")
			}

			return initialize(cc)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cc := GetContext(cmd)
			return tui.RunInteractive(cc.Cfg, cc.SecretsMgr, cc.SaveConfig, cc.LaunchClaude)
		},
	}

	// Ensure a base context exists for the root command
	root.SetContext(context.Background())

	// Bind flags directly to CmdContext fields
	root.PersistentFlags().StringVar(&cc.cfgFile, "config", "", "config file (default is $XDG_CONFIG_HOME/skint/config.yaml)")
	root.PersistentFlags().BoolVarP(&cc.Verbose, "verbose", "v", false, "verbose output")
	root.PersistentFlags().BoolVarP(&cc.Quiet, "quiet", "q", false, "minimal output")
	root.PersistentFlags().BoolVarP(&cc.YesMode, "yes", "y", false, "auto-confirm prompts")
	root.PersistentFlags().BoolVar(&cc.NoInput, "no-input", false, "non-interactive mode")
	root.PersistentFlags().BoolVar(&cc.NoColor, "no-color", false, "disable colours")
	root.PersistentFlags().BoolVar(&cc.NoBanner, "no-banner", false, "hide banner")
	root.PersistentFlags().StringVar(&cc.OutputFormat, "output", "", "output format: human, json, plain (default: output_format from config, else human)")
	root.PersistentFlags().StringVar(&cc.BinDir, "bin-dir", "", "directory for skint and generated scripts (default $SKINT_BIN, else ~/.local/bin)")

	// Claude passthrough flags
	root.PersistentFlags().StringVar(&resumeSession, "resume", "", "resume a Claude session by ID")
	root.PersistentFlags().BoolVarP(&continueSession, "continue", "c", false, "continue the most recent Claude session")

	return &RootCmd{root}
}

// initialize sets up the configuration and secrets managers
func initialize(cc *CmdContext) error {
	// Fail before touching the config so a typo can't trigger an upgrade or
	// migration prompt first.
	if cc.OutputFormat != "" && !config.IsOutputFormat(cc.OutputFormat) {
		return fmt.Errorf("invalid --output %q: must be %s, %s or %s", cc.OutputFormat, config.FormatHuman, config.FormatJSON, config.FormatPlain)
	}

	// Run-only switches. SKINT_NO_COLOR, SKINT_NO_BANNER and
	// SKINT_OUTPUT_FORMAT map to config fields, so config.Manager applies them.
	for name, field := range map[string]*bool{
		"SKINT_VERBOSE":  &cc.Verbose,
		"SKINT_QUIET":    &cc.Quiet,
		"SKINT_YES":      &cc.YesMode,
		"SKINT_NO_INPUT": &cc.NoInput,
	} {
		if b, ok := config.EnvBool(name); ok && b {
			*field = true
		}
	}

	// Create config manager
	var err error
	if cc.cfgFile != "" {
		cc.ConfigMgr, err = config.NewManagerWithPath(cc.cfgFile)
	} else {
		cc.ConfigMgr, err = config.NewManager()
	}
	if err != nil {
		return fmt.Errorf("failed to initialise config: %w", err)
	}

	// Load config
	if err := cc.ConfigMgr.Load(); err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Flags are recorded as overrides so Save never writes them to config.yaml.
	if err := cc.ConfigMgr.ApplyFlagOverrides(config.FlagOverrides{
		NoColor:      cc.NoColor,
		NoBanner:     cc.NoBanner,
		OutputFormat: cc.OutputFormat,
	}); err != nil {
		return err
	}

	cc.Cfg = cc.ConfigMgr.Get()
	showUpgradeNotice(cc)

	// Initialise UI
	ui.Init(cc.Cfg)

	// Create secrets manager
	cc.SecretsMgr, err = secrets.NewManager(cc.Cfg.ForceFileStore)
	if err != nil {
		return fmt.Errorf("failed to initialise secrets: %w", err)
	}

	// Check for old installation and offer migration
	migration, err := config.NewMigration()
	if err != nil {
		return err
	}
	if migration.HasOldInstallation() && !cc.NoInput && !cc.CfgFileExists() {
		// Auto-migrate in quiet mode
		if cc.Quiet {
			if err := cc.RunMigration(); err != nil {
				return fmt.Errorf("auto-migration failed: %w", err)
			}
		} else {
			ui.Info("Existing Skint installation detected.")
			if ui.Confirm("Migrate from old version?", true) {
				if err := cc.RunMigration(); err != nil {
					return fmt.Errorf("migration failed: %w", err)
				}
			}
		}
	}

	// Load API keys for providers
	cc.LoadProviderKeys()

	return nil
}
