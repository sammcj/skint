package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/launcher"
	"github.com/sammcj/skint/internal/providers"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewGenerateCmd creates the generate-scripts command
func NewGenerateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "generate-scripts",
		Short: "Generate shell scripts for providers",
		Long: `Generate shell scripts for all configured providers.

This creates a script named skint-<provider> (e.g. skint-zai) for each
provider in the bin directory ($SKINT_BIN, --bin-dir, or ~/.local/bin).
Scripts embed the provider's API key, so they are written owner-only.`,
		RunE: runGenerate,
	}
}

func runGenerate(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)

	binDir, err := cc.binDir()
	if err != nil {
		return fmt.Errorf("failed to get bin directory: %w", err)
	}

	// Ensure bin directory exists
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("failed to create bin directory: %w", err)
	}

	// Generate scripts for all providers
	generated := 0
	failed := 0

	for _, p := range cc.Cfg.Providers {
		// A native script would export provider-clearing unsets and the
		// marker, overriding the user's own Anthropic or Bedrock setup.
		if p.Name == "native" {
			continue
		}
		// Load any referenced key, including for custom providers that don't
		// require one but have one set.
		if p.GetAPIKey() == "" && p.APIKeyRef != "" {
			key, err := cc.SecretsMgr.RetrieveByReference(p.APIKeyRef)
			if err != nil {
				if cc.Verbose {
					ui.Warning("Skipping %s: API key not available", p.Name)
				}
				failed++
				continue
			}
			p.SetResolvedAPIKey(key)
		}

		// Generate script
		provider, err := providers.FromConfig(p)
		if err != nil {
			if cc.Verbose {
				ui.Warning("Skipping %s: %v", p.Name, err)
			}
			failed++
			continue
		}
		if err := launcher.GenerateScript(provider, binDir); err != nil {
			if cc.Verbose {
				ui.Warning("Failed to generate script for %s: %v", p.Name, err)
			}
			failed++
			continue
		}

		generated++
	}

	// Output results
	if cc.Cfg.OutputFormat == config.FormatJSON {
		return cc.Output(map[string]any{
			"generated": generated,
			"failed":    failed,
			"bin_dir":   binDir,
		})
	}

	if cc.Cfg.OutputFormat == config.FormatPlain {
		fmt.Printf("Generated %d scripts in %s\n", generated, binDir)
		return nil
	}

	// Human-readable
	fmt.Println()
	ui.Success("Generated %d scripts in %s", generated, binDir)

	if generated > 0 {
		ui.Warning("Scripts embed provider API keys in plaintext (written 0700, owner-only).")
	}

	if failed > 0 {
		ui.Warning("Failed to generate %d scripts", failed)
	}

	// Check PATH
	if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), binDir) {
		ui.Warning("\n'%s' is not in your PATH.", binDir)
		ui.Info("Add it to your shell profile:")
		ui.Dim("  export PATH=\"%s:$PATH\"\n", binDir)
	}

	return nil
}
