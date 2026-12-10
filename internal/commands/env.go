package commands

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/launcher"
	"github.com/sammcj/skint/internal/providers"
	"github.com/spf13/cobra"
)

// NewEnvCmd creates the env command
func NewEnvCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "env [provider]",
		Short: "Print shell export statements for a provider",
		Long: `Print shell export statements for the active (or specified) provider.

Add this to your shell profile to have Claude always use the configured provider:

  eval "$(skint env)"

Or for a specific provider:

  eval "$(skint env openrouter)"`,
		Args: cobra.MaximumNArgs(1),
		RunE: runEnv,
	}

	cmd.Flags().Bool("unset", false, "print unset statements instead (to clear provider env vars)")

	return cmd
}

func runEnv(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)

	unset, _ := cmd.Flags().GetBool("unset")
	if unset {
		return printUnsetStatements(cmd, cc)
	}

	// Determine which provider to use
	providerName := cc.Cfg.DefaultProvider
	if len(args) > 0 {
		providerName = args[0]
	}

	if providerName == "" || providerName == "native" {
		// Native Anthropic - no env vars needed, just unset any existing ones
		if cc.Cfg.OutputFormat == config.FormatHuman {
			fmt.Fprintln(cmd.OutOrStdout(), "# skint: using native Anthropic (no env overrides)")
		}
		return printUnsetStatements(cmd, cc)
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

	envVars := launcher.ProviderVars(provider)
	extras := launcher.EnvExtras(cc.Cfg)

	switch cc.Cfg.OutputFormat {
	case config.FormatJSON:
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(envVars)
	case config.FormatPlain:
		for _, k := range slices.Sorted(maps.Keys(envVars)) {
			fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", k, envVars[k])
		}
	default:
		fmt.Fprintf(cmd.OutOrStdout(), "# skint: provider %s\n", provider.DisplayName())
		fmt.Fprint(cmd.OutOrStdout(), launcher.ShellExports(envVars, extras...))
	}

	return nil
}

// printUnsetStatements clears every variable skint may have exported.
func printUnsetStatements(cmd *cobra.Command, cc *CmdContext) error {
	vars := slices.Concat(launcher.ProviderEnvVars, launcher.EnvExtras(cc.Cfg))
	slices.Sort(vars)
	vars = slices.Compact(vars)
	if cc.Cfg.OutputFormat == config.FormatJSON {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(map[string][]string{"unset": vars})
	}
	for _, v := range vars {
		fmt.Fprintf(cmd.OutOrStdout(), "unset %s\n", v)
	}
	return nil
}
