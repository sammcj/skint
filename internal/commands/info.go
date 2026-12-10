package commands

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewInfoCmd creates the info command
func NewInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <provider>",
		Short: "Show provider details",
		Long:  "Display detailed information about a specific provider.",
		Args:  cobra.ExactArgs(1),
		RunE:  runInfo,
	}
}

// tierPairs renders a tier map as "tier=value" in ModelTiers order.
func tierPairs(m map[string]string) []string {
	var out []string
	for _, tier := range config.ModelTiers {
		if v, ok := m[tier]; ok {
			out = append(out, tier+"="+cmp.Or(v, "(not set)"))
		}
	}
	return out
}

// envKeys returns the names of a provider's extra env variables. Values are
// never shown because they may hold credentials.
func envKeys(p *config.Provider) []string {
	return slices.Sorted(maps.Keys(p.Env))
}

func providerConfigured(p *config.Provider) bool {
	return !p.NeedsAPIKey() || p.GetAPIKey() != ""
}

func runInfo(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)
	name := args[0]

	p := cc.Cfg.GetProvider(name)
	if p == nil {
		return fmt.Errorf("provider not found: %s", name)
	}

	switch cc.Cfg.OutputFormat {
	case config.FormatJSON:
		return cc.Output(map[string]any{
			"name":           p.Name,
			"display_name":   p.DisplayName,
			"description":    p.Description,
			"type":           p.Type,
			"api_type":       p.APIType,
			"base_url":       p.BaseURL,
			"api_key_ref":    p.APIKeyRef,
			"key_env_var":    p.KeyEnvVar,
			"default_model":  p.DefaultModel,
			"model":          p.Model,
			"model_mappings": p.ModelMappings,
			"model_names":    p.ModelNames,
			"env_keys":       envKeys(p),
			"configured":     providerConfigured(p),
		})
	case config.FormatPlain:
		fmt.Printf("Name: %s\n", p.Name)
		fmt.Printf("Type: %s\n", p.Type)
		fmt.Printf("BaseURL: %s\n", p.BaseURL)
		fmt.Printf("Model: %s\n", p.EffectiveModel())
		for _, kv := range tierPairs(p.ModelMappings) {
			tier, v, _ := strings.Cut(kv, "=")
			fmt.Printf("ModelMapping.%s: %s\n", tier, v)
		}
		for _, kv := range tierPairs(p.ModelNames) {
			tier, v, _ := strings.Cut(kv, "=")
			fmt.Printf("ModelName.%s: %s\n", tier, v)
		}
		if keys := envKeys(p); len(keys) > 0 {
			fmt.Printf("Env: %s\n", strings.Join(keys, ","))
		}
		return nil
	}

	fmt.Println()
	ui.Log("%s: %s", ui.Bold("Provider"), ui.Yellow(p.Name))
	ui.Separator(40)

	if p.DisplayName != "" {
		ui.Log("Display Name: %s", p.DisplayName)
	}
	if p.Description != "" {
		ui.Log("Description:  %s", p.Description)
	}
	ui.Log("Type:         %s", p.Type)
	if p.APIType != "" {
		ui.Log("API Type:     %s", p.APIType)
	}
	if p.BaseURL != "" {
		ui.Log("Base URL:     %s", p.BaseURL)
	}
	if model := p.EffectiveModel(); model != "" {
		ui.Log("Model:        %s", model)
	}

	switch {
	case p.GetAPIKey() != "":
		ui.Log("API Key:      %s", ui.Green("configured"))
		if cc.Verbose {
			ui.Dim("              %s\n", ui.MaskKey(p.GetAPIKey()))
		}
	case p.NeedsAPIKey():
		ui.Log("API Key:      %s", ui.Red("not set"))
	}
	if p.AuthToken != "" {
		ui.Log("Auth Token:   %s", ui.Green("configured"))
	}

	if pairs := tierPairs(p.ModelMappings); len(pairs) > 0 {
		ui.Log("Model Mappings:")
		for _, kv := range pairs {
			tier, v, _ := strings.Cut(kv, "=")
			ui.Dim("  %-9s %s\n", tier+":", v)
		}
	}
	if pairs := tierPairs(p.ModelNames); len(pairs) > 0 {
		ui.Log("Model Names:")
		for _, kv := range pairs {
			tier, v, _ := strings.Cut(kv, "=")
			ui.Dim("  %-9s %s\n", tier+":", v)
		}
	}
	if keys := envKeys(p); len(keys) > 0 {
		ui.Log("Extra Env:    %s", strings.Join(keys, ", "))
	}

	fmt.Println()
	return nil
}
