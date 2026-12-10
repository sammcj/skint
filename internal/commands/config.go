package commands

import (
	"fmt"
	"strings"

	"github.com/sammcj/skint/internal/tui"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewConfigCmd creates the config command
func NewConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config [provider]",
		Short: "Configure providers",
		Long: `Configure LLM providers for use with Claude Code.

Launch an interactive TUI to configure providers, or specify a provider name to configure it directly.`,
		Example: `  skint config           # Interactive TUI
  skint config zai       # Configure Z.AI
  skint config openrouter # Configure OpenRouter`,
		RunE: runConfig,
	}

	cmd.AddCommand(NewConfigAddCmd())
	cmd.AddCommand(NewConfigRemoveCmd())

	return cmd
}

func runConfig(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)

	// Check if provider name was given
	if len(args) > 0 {
		return configureProviderWithTUI(cc, args[0])
	}

	// Always use TUI
	return tui.RunInteractive(cc.Cfg, cc.SecretsMgr, cc.SaveConfig, cc.LaunchClaude)
}

func configureProviderWithTUI(cc *CmdContext, name string) error {
	// Opens straight on the provider's config screen; unknown names error out
	// before the TUI starts.
	return tui.RunInteractiveFor(cc.Cfg, cc.SecretsMgr, name, cc.SaveConfig, cc.LaunchClaude)
}

// NewConfigAddCmd creates the config add command
func NewConfigAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <provider>",
		Short: "Add a new provider",
		Long:  "Add a new provider configuration using the interactive TUI.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cc := GetContext(cmd)
			return configureProviderWithTUI(cc, args[0])
		},
	}
}

// NewConfigRemoveCmd creates the config remove command
func NewConfigRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "remove <provider>",
		Aliases: []string{"rm"},
		Short:   "Remove a provider configuration",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cc := GetContext(cmd)
			name := args[0]

			if !cc.YesMode {
				if !ui.Confirm(fmt.Sprintf("Remove provider '%s'?", name), false) {
					ui.Info("Cancelled")
					return nil
				}
			}

			return removeProvider(cc, name)
		},
	}
}

// removeProvider drops a provider from the config, then deletes its stored
// key. The key goes only after the save succeeds, so a failed save never
// leaves a configured provider without its key.
func removeProvider(cc *CmdContext, name string) error {
	p := cc.Cfg.GetProvider(name)
	if p == nil {
		return fmt.Errorf("provider not found: %s", name)
	}

	cc.Cfg.RemoveProvider(name)
	if cc.Cfg.DefaultProvider == name {
		cc.Cfg.DefaultProvider = ""
		ui.Warning("%s was the default provider; no default is set now (skint will use native Anthropic)", name)
	}

	if err := cc.SaveConfig(); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	if _, keyName, ok := strings.Cut(p.APIKeyRef, ":"); ok && keyName != "" {
		if err := cc.SecretsMgr.Delete(keyName); err != nil {
			ui.Warning("Removed %s but could not delete its stored API key: %v", name, err)
		}
	}

	ui.Success("Removed provider: %s", name)
	return nil
}
