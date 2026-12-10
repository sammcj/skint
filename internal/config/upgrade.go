package config

import (
	"fmt"
	"maps"
	"slices"
)

// legacyVersions are config versions Upgrade knows how to migrate. An empty
// version predates the field. Anything else that isn't ConfigVersion was
// written by a newer skint and is left alone.
var legacyVersions = []string{"", "1.0"}

// StringUpgrade replaces a stored value with New when it still equals one of
// the Old values a previous release shipped. A customised value is kept.
type StringUpgrade struct {
	Old []string
	New string
}

// MappingsUpgrade is StringUpgrade for model_mappings.
type MappingsUpgrade struct {
	Old []map[string]string
	New map[string]string
}

// DefaultsUpgrade lists the registry defaults that changed for one built-in
// provider. Type guards against a custom provider that reuses the name.
type DefaultsUpgrade struct {
	Type          string
	DisplayName   StringUpgrade
	Description   StringUpgrade
	BaseURL       StringUpgrade
	DefaultModel  StringUpgrade
	KeyEnvVar     StringUpgrade
	ModelMappings MappingsUpgrade
}

// DefaultsUpgrades records registry defaults changed in config version 1.1.
// The New values must match the provider registry; a test in the providers
// package enforces that.
var DefaultsUpgrades = map[string]DefaultsUpgrade{
	"zai": {
		Type:          ProviderTypeBuiltin,
		Description:   StringUpgrade{Old: []string{"Z.AI International (GLM-5)"}, New: "Z.AI International (GLM-5.4)"},
		DefaultModel:  StringUpgrade{Old: []string{"glm-5"}, New: "glm-5.4[1m]"},
		ModelMappings: MappingsUpgrade{Old: []map[string]string{{"haiku": "glm-5", "sonnet": "glm-5", "opus": "glm-5"}}, New: map[string]string{"haiku": "glm-5.3-flash[1m]"}},
	},
	"minimax": {
		Type:         ProviderTypeBuiltin,
		Description:  StringUpgrade{Old: []string{"MiniMax International (M2.5)"}, New: "MiniMax International (M4)"},
		DefaultModel: StringUpgrade{Old: []string{"MiniMax-M2.5"}, New: "MiniMax-M4[1m]"},
	},
	"kimi": {
		Type:          ProviderTypeBuiltin,
		DisplayName:   StringUpgrade{Old: []string{"Kimi"}, New: "Kimi Code"},
		Description:   StringUpgrade{Old: []string{"Kimi K2.5"}, New: "Kimi Code (K3.1 Pro)"},
		DefaultModel:  StringUpgrade{Old: []string{"kimi-k2.5"}, New: "k3.1-pro"},
		KeyEnvVar:     StringUpgrade{Old: []string{""}, New: "ANTHROPIC_API_KEY"},
		ModelMappings: MappingsUpgrade{Old: []map[string]string{{"small": "kimi-k2.5"}}},
	},
	"moonshot": {
		Type:         ProviderTypeBuiltin,
		Description:  StringUpgrade{Old: []string{"Moonshot AI (Kimi K2.5)"}, New: "Moonshot AI (Kimi K3)"},
		DefaultModel: StringUpgrade{Old: []string{"kimi-k2.5"}, New: "kimi-k3[1m]"},
	},
	"deepseek": {
		Type:          ProviderTypeBuiltin,
		Description:   StringUpgrade{Old: []string{"DeepSeek Chat"}, New: "DeepSeek (Flash)"},
		DefaultModel:  StringUpgrade{Old: []string{"deepseek-chat"}, New: "deepseek-flash[1m]"},
		ModelMappings: MappingsUpgrade{Old: []map[string]string{{"small": "deepseek-chat"}}, New: map[string]string{"haiku": "deepseek-flash", "subagent": "deepseek-flash"}},
	},
}

// NeedsUpgrade reports whether Upgrade would migrate c.
func NeedsUpgrade(c *Config) bool {
	return slices.Contains(legacyVersions, c.Version)
}

// Upgrade migrates a config written by an older skint to ConfigVersion in place
// and returns one human-readable note per change. Configs already at (or newer
// than) ConfigVersion are returned untouched with no notes.
func Upgrade(c *Config) []string {
	if !NeedsUpgrade(c) {
		return nil
	}

	var notes []string
	for _, p := range c.Providers {
		if u, ok := DefaultsUpgrades[p.Name]; ok && p.Type == u.Type {
			notes = append(notes, u.apply(p)...)
		}
		notes = append(notes, upgradeSmallTier(p)...)
		notes = append(notes, dropUnknownTiers(p)...)
		// A local base_url is the user's own server, so the port is reported
		// rather than rewritten.
		if p.Name == "llamacpp" && p.Type == ProviderTypeLocal && p.BaseURL == "http://localhost:8000" {
			notes = append(notes, "llamacpp: base_url kept at http://localhost:8000; llama-server now defaults to port 9931, so update base_url if you start it without --port")
		}
		// api.kimi.com is Kimi's China endpoint, which skint used to default
		// to. Keys may be region-bound, so the host isn't rewritten.
		if p.Name == "kimi" && p.Type == ProviderTypeBuiltin && p.BaseURL == "https://api.kimi.com/coding/" {
			notes = append(notes, "kimi: base_url kept at https://api.kimi.com/coding/ (Kimi's China endpoint); overseas accounts should set it to https://api.kimi.ai/coding/")
		}
		if p.Type == ProviderTypeCustom && p.APIType == APITypeOpenAI {
			notes = append(notes, fmt.Sprintf(
				"%s: OpenAI-compatible endpoints can't be used by Claude Code, so skint will refuse to launch this provider. Point base_url at an Anthropic Messages API endpoint and set api_type: anthropic, or remove it with 'skint config remove %s'",
				p.Name, p.Name))
		}
	}

	c.Version = ConfigVersion
	return notes
}

func (u DefaultsUpgrade) apply(p *Provider) []string {
	var notes []string
	str := func(field string, cur *string, s StringUpgrade) {
		if s.Old != nil && slices.Contains(s.Old, *cur) && *cur != s.New {
			// Labels change silently; they'd only clutter the notice
			if field != "" {
				notes = append(notes, fmt.Sprintf("%s: %s %q -> %q", p.Name, field, *cur, s.New))
			}
			*cur = s.New
		}
	}
	str("", &p.DisplayName, u.DisplayName)
	str("", &p.Description, u.Description)
	str("base_url", &p.BaseURL, u.BaseURL)
	str("default_model", &p.DefaultModel, u.DefaultModel)
	oldKeyVar := p.KeyEnvVar
	str("key_env_var", &p.KeyEnvVar, u.KeyEnvVar)
	if p.KeyEnvVar != oldKeyVar && p.KeyEnvVar == "ANTHROPIC_API_KEY" {
		notes = append(notes, p.Name+": Claude Code asks once whether to use this key; answer Yes, otherwise it may send your claude.ai login to this provider instead")
	}

	for _, old := range u.ModelMappings.Old {
		if maps.Equal(old, p.ModelMappings) {
			notes = append(notes, fmt.Sprintf("%s: model_mappings %v -> %v", p.Name, old, u.ModelMappings.New))
			p.ModelMappings = maps.Clone(u.ModelMappings.New)
			break
		}
	}
	return notes
}

// dropUnknownTiers removes model_mappings keys 1.0 silently ignored but 1.1
// validation rejects, so an old config with a typo still loads.
func dropUnknownTiers(p *Provider) []string {
	var notes []string
	for _, k := range slices.Sorted(maps.Keys(p.ModelMappings)) {
		if !IsModelTier(k) {
			delete(p.ModelMappings, k)
			notes = append(notes, fmt.Sprintf("%s: removed unknown model_mappings key %q (valid: %v)", p.Name, k, ModelTiers))
		}
	}
	return notes
}

// upgradeSmallTier renames the pre-1.1 "small" mapping, which set the
// deprecated ANTHROPIC_SMALL_FAST_MODEL, to "haiku" (its replacement).
func upgradeSmallTier(p *Provider) []string {
	small, ok := p.ModelMappings["small"]
	if !ok {
		return nil
	}
	delete(p.ModelMappings, "small")
	if _, hasHaiku := p.ModelMappings[TierHaiku]; hasHaiku {
		return []string{fmt.Sprintf("%s: removed model_mappings.small (deprecated; haiku is already set)", p.Name)}
	}
	p.ModelMappings[TierHaiku] = small
	return []string{fmt.Sprintf("%s: model_mappings.small renamed to haiku (ANTHROPIC_SMALL_FAST_MODEL is deprecated)", p.Name)}
}
