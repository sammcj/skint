package commands

import (
	"fmt"
	"strings"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewListCmd creates the list command
func NewListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List configured providers",
		Long:    "Display a list of all configured LLM providers.",
		RunE:    runList,
	}
}

func runList(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)

	if len(cc.Cfg.Providers) == 0 {
		if cc.Cfg.OutputFormat == config.FormatJSON {
			fmt.Println(`{"providers":[]}`)
			return nil
		}
		ui.Warning("No providers configured")
		ui.NextSteps([]string{
			"Configure a provider: " + ui.Green("skint config"),
		})
		return nil
	}

	// JSON output
	if cc.Cfg.OutputFormat == config.FormatJSON {
		type providerJSON struct {
			Name          string            `json:"name"`
			DisplayName   string            `json:"display_name"`
			Type          string            `json:"type"`
			BaseURL       string            `json:"base_url,omitempty"`
			Model         string            `json:"model,omitempty"`
			ModelMappings map[string]string `json:"model_mappings,omitempty"`
			ModelNames    map[string]string `json:"model_names,omitempty"`
			EnvKeys       []string          `json:"env_keys,omitempty"`
			Configured    bool              `json:"configured"`
		}

		var result []providerJSON
		for _, p := range cc.Cfg.Providers {
			result = append(result, providerJSON{
				Name:          p.Name,
				DisplayName:   p.DisplayName,
				Type:          p.Type,
				BaseURL:       p.BaseURL,
				Model:         p.EffectiveModel(),
				ModelMappings: p.ModelMappings,
				ModelNames:    p.ModelNames,
				EnvKeys:       envKeys(p),
				Configured:    providerConfigured(p),
			})
		}

		return cc.Output(map[string]any{"providers": result})
	}

	// Plain output
	if cc.Cfg.OutputFormat == config.FormatPlain {
		for _, p := range cc.Cfg.Providers {
			fmt.Println(p.Name)
		}
		return nil
	}

	// Human-readable output
	ui.Log("\n%s (%d):\n", ui.Bold("Available Providers"), len(cc.Cfg.Providers))

	for _, p := range cc.Cfg.Providers {
		ui.ListItem(providerConfigured(p), "%s", ui.Yellow(p.Name))

		if p.DisplayName != "" && p.DisplayName != p.Name {
			ui.Dim("          %s\n", p.DisplayName)
		}

		if p.Description != "" {
			ui.Dim("          %s\n", p.Description)
		}

		model := p.EffectiveModel()
		if model != "" {
			ui.Dim("          Model: %s\n", model)
		}
		if pairs := tierPairs(p.ModelMappings); len(pairs) > 0 {
			ui.Dim("          Tiers: %s\n", strings.Join(pairs, ", "))
		}
		if keys := envKeys(p); len(keys) > 0 {
			ui.Dim("          Env:   %s\n", strings.Join(keys, ", "))
		}
	}

	ui.Log("")
	ui.Log("Run: %s", ui.Green("skint use <name>"))

	return nil
}
