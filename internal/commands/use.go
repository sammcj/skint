package commands

import (
	"fmt"

	"github.com/sammcj/skint/internal/launcher"
	"github.com/sammcj/skint/internal/providers"
	"github.com/spf13/cobra"
)

// NewUseCmd creates the use command
func NewUseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "use <provider> [args...]",
		Short: "Launch Claude with a specific provider",
		Long: `Launch Claude Code using the specified provider.

This sets the appropriate environment variables and execs Claude.
Skint flags go before the provider name; everything after it is passed
to Claude, after any claude_args from the config.`,
		Example: `  skint use zai                    # Use Z.AI
  skint use zai --model glm-4.7    # Override model
  skint --continue use ollama      # Continue the last session on Ollama`,
		Args: cobra.MinimumNArgs(1),
		RunE: runUse,
	}
	// Stop flag parsing at the provider name so claude's flags (e.g. --model)
	// pass through untouched while skint's own flags before it still work.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func runUse(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)
	providerName := args[0]

	// Check if claude is installed
	if err := launcher.CheckClaude(); err != nil {
		return err
	}

	// Native keeps the user's own Claude Code setup, as in the TUI and exec.
	if providerName == "native" {
		l, err := launcher.New(cc.Cfg)
		if err != nil {
			return fmt.Errorf("failed to create launcher: %w", err)
		}
		return l.LaunchNative(cc.claudeArgs(args[1:]))
	}

	// Resolve provider config and load API key
	p, err := cc.ResolveProvider(providerName)
	if err != nil {
		return err
	}

	// Convert to provider interface
	provider, err := providers.FromConfig(p)
	if err != nil {
		return fmt.Errorf("failed to create provider %s: %w", providerName, err)
	}

	// Create launcher
	l, err := launcher.New(cc.Cfg)
	if err != nil {
		return fmt.Errorf("failed to create launcher: %w", err)
	}

	// Launch Claude - replaces the current process on Unix
	return l.Launch(provider, cc.claudeArgs(args[1:]))
}
