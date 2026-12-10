package config

import (
	"fmt"
	"regexp"
	"slices"
)

// envNamePattern is a POSIX shell variable name. env keys are written unquoted
// into `skint env` output and generated scripts, so anything else is unsafe.
var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ConfigVersion is the current configuration file format version. Bump it when
// Upgrade gains a step, so existing configs are rewritten and users notified.
const ConfigVersion = "1.1"

// Config represents the complete Skint configuration
type Config struct {
	Version         string      `yaml:"version" mapstructure:"version"`
	DefaultProvider string      `yaml:"default_provider" mapstructure:"default_provider"`
	OutputFormat    string      `yaml:"output_format" mapstructure:"output_format"`
	ColorEnabled    bool        `yaml:"color_enabled" mapstructure:"color_enabled"`
	NoBanner        bool        `yaml:"no_banner" mapstructure:"no_banner"`
	ForceFileStore  bool        `yaml:"force_file_store,omitempty" mapstructure:"force_file_store"`
	ClaudeArgs      []string    `yaml:"claude_args,omitempty" mapstructure:"claude_args"`
	Providers       []*Provider `yaml:"providers" mapstructure:"providers"`
}

// Provider represents a single LLM provider configuration
type Provider struct {
	// Core identification
	Name        string `yaml:"name" mapstructure:"name"`
	Type        string `yaml:"type" mapstructure:"type"`
	DisplayName string `yaml:"display_name" mapstructure:"display_name"`
	Description string `yaml:"description" mapstructure:"description"`

	// Connection details
	BaseURL string `yaml:"base_url,omitempty" mapstructure:"base_url"`
	APIKey  string `yaml:"api_key,omitempty" mapstructure:"api_key"` // For migration only

	// API key reference format: "keyring:<name>" or "file:<name>"
	APIKeyRef string `yaml:"api_key_ref,omitempty" mapstructure:"api_key_ref"`

	// Model configuration
	// DefaultModel is the primary model for builtin providers (the provider's default offering).
	// Model is the specific model ID for OpenRouter/custom providers (user-selected).
	// Use EffectiveModel() to get whichever is set.
	DefaultModel string `yaml:"default_model,omitempty" mapstructure:"default_model"`
	Model        string `yaml:"model,omitempty" mapstructure:"model"`

	// ModelMappings maps a Claude Code model tier (see ModelTiers) to the
	// provider's model ID. Tiers left unset fall back to EffectiveModel() for
	// third-party endpoints, so Claude Code never sends claude-* IDs to them.
	ModelMappings map[string]string `yaml:"model_mappings,omitempty" mapstructure:"model_mappings"`

	// ModelNames sets the label Claude Code's /model picker shows for a tier.
	ModelNames map[string]string `yaml:"model_names,omitempty" mapstructure:"model_names"`

	// Env holds extra variables passed to claude for this provider, e.g.
	// CLAUDE_CODE_AUTO_COMPACT_WINDOW or CLAUDE_CODE_EFFORT_LEVEL. Applied last,
	// so it can also override anything skint derives.
	Env map[string]string `yaml:"env,omitempty" mapstructure:"env"`

	// Local provider specific
	AuthToken string `yaml:"auth_token,omitempty" mapstructure:"auth_token"`

	// Custom provider specific. Only "anthropic" can launch; "openai" is kept
	// so configs written by older versions still load and can be reported.
	APIType string `yaml:"api_type,omitempty" mapstructure:"api_type"`

	// Env var override for API key (e.g. ANTHROPIC_API_KEY instead of ANTHROPIC_AUTH_TOKEN)
	KeyEnvVar string `yaml:"key_env_var,omitempty" mapstructure:"key_env_var"`

	// Internal: loaded from keyring/file
	resolvedAPIKey string
}

// Provider types
const (
	ProviderTypeBuiltin    = "builtin"
	ProviderTypeOpenRouter = "openrouter"
	ProviderTypeLocal      = "local"
	ProviderTypeCustom     = "custom"
)

// API types for custom providers
const (
	APITypeAnthropic = "anthropic"
	// APITypeOpenAI is no longer launchable: Claude Code only speaks the
	// Anthropic Messages API and ignores OPENAI_* variables.
	APITypeOpenAI = "openai"
)

// Model tiers Claude Code lets a provider remap. These are the valid keys of
// Provider.ModelMappings; all but TierSubagent are valid in Provider.ModelNames.
const (
	TierOpus     = "opus"
	TierSonnet   = "sonnet"
	TierHaiku    = "haiku"
	TierFable    = "fable"
	TierSubagent = "subagent"
)

// ModelTiers lists the tiers in display order.
var ModelTiers = []string{TierOpus, TierSonnet, TierHaiku, TierFable, TierSubagent}

// IsModelTier reports whether name is a valid ModelMappings key.
func IsModelTier(name string) bool {
	return slices.Contains(ModelTiers, name)
}

// Output formats
const (
	FormatHuman = "human"
	FormatJSON  = "json"
	FormatPlain = "plain"
)

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	if c.Version == "" {
		c.Version = ConfigVersion
	}

	if c.OutputFormat == "" {
		c.OutputFormat = FormatHuman
	}

	if c.OutputFormat != FormatHuman && c.OutputFormat != FormatJSON && c.OutputFormat != FormatPlain {
		return fmt.Errorf("invalid output format: %s", c.OutputFormat)
	}

	// Validate providers
	names := make(map[string]bool)
	for i, p := range c.Providers {
		if p.Name == "" {
			return fmt.Errorf("provider at index %d has no name", i)
		}
		if names[p.Name] {
			return fmt.Errorf("duplicate provider name: %s", p.Name)
		}
		names[p.Name] = true

		if err := p.Validate(); err != nil {
			return fmt.Errorf("provider %s: %w", p.Name, err)
		}
	}

	// Validate default provider exists in the providers list.
	// "native" is exempt: it's a built-in that requires no configuration entry.
	if c.DefaultProvider != "" && c.DefaultProvider != "native" {
		if _, ok := names[c.DefaultProvider]; !ok {
			return fmt.Errorf("default provider %s not found in providers list", c.DefaultProvider)
		}
	}

	return nil
}

// Validate checks if the provider configuration is valid
func (p *Provider) Validate() error {
	if p.Type == "" {
		return fmt.Errorf("provider type is required")
	}

	validTypes := map[string]bool{
		ProviderTypeBuiltin:    true,
		ProviderTypeOpenRouter: true,
		ProviderTypeLocal:      true,
		ProviderTypeCustom:     true,
	}
	if !validTypes[p.Type] {
		return fmt.Errorf("invalid provider type: %s", p.Type)
	}

	// Built-in, openrouter, and custom providers need base URL.
	// Exceptions: "native" and "anthropic" use Anthropic's default endpoint.
	if p.Type != ProviderTypeLocal && p.Name != "native" && p.Name != "anthropic" && p.BaseURL == "" {
		return fmt.Errorf("base_url is required for %s providers", p.Type)
	}

	// Custom providers must have a valid API type
	if p.Type == ProviderTypeCustom && p.APIType != "" && p.APIType != APITypeAnthropic && p.APIType != APITypeOpenAI {
		return fmt.Errorf("invalid api_type %q: must be %q or %q", p.APIType, APITypeAnthropic, APITypeOpenAI)
	}

	for tier := range p.ModelMappings {
		if !IsModelTier(tier) {
			return fmt.Errorf("invalid model_mappings key %q: must be one of %v", tier, ModelTiers)
		}
	}
	for k := range p.Env {
		if !envNamePattern.MatchString(k) {
			return fmt.Errorf("invalid env variable name %q", k)
		}
	}
	for tier := range p.ModelNames {
		if !IsModelTier(tier) || tier == TierSubagent {
			return fmt.Errorf("invalid model_names key %q: must be one of %v", tier, ModelTiers[:4])
		}
	}

	return nil
}

// GetProvider retrieves a provider by name
func (c *Config) GetProvider(name string) *Provider {
	for _, p := range c.Providers {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// AddProvider adds a provider to the configuration
func (c *Config) AddProvider(p *Provider) error {
	if c.GetProvider(p.Name) != nil {
		return fmt.Errorf("provider %s already exists", p.Name)
	}
	if err := p.Validate(); err != nil {
		return err
	}
	c.Providers = append(c.Providers, p)
	return nil
}

// RemoveProvider removes a provider by name
func (c *Config) RemoveProvider(name string) bool {
	for i, p := range c.Providers {
		if p.Name == name {
			c.Providers = append(c.Providers[:i], c.Providers[i+1:]...)
			return true
		}
	}
	return false
}

// SetResolvedAPIKey sets the resolved API key (from keyring/file)
func (p *Provider) SetResolvedAPIKey(key string) {
	p.resolvedAPIKey = key
}

// GetAPIKey returns the resolved API key
func (p *Provider) GetAPIKey() string {
	return p.resolvedAPIKey
}

// EffectiveModel returns the model to use. A user-selected Model always takes
// precedence over the provider's registry DefaultModel; returns empty if neither
// is set.
func (p *Provider) EffectiveModel() string {
	if p.Model != "" {
		return p.Model
	}
	return p.DefaultModel
}

// NeedsAPIKey returns true if this provider requires an API key.
// Local and custom providers (often unauthenticated proxies) and the native
// Anthropic provider do not need one.
func (p *Provider) NeedsAPIKey() bool {
	return p.Type != ProviderTypeLocal && p.Type != ProviderTypeCustom && p.Name != "native"
}

// IsConfigured returns true if this provider has been fully configured.
// Checks APIKeyRef (persisted reference) rather than the runtime-resolved key,
// so it works correctly for providers configured during the current session.
func (p *Provider) IsConfigured() bool {
	if !p.NeedsAPIKey() {
		return true
	}
	return p.APIKeyRef != "" || p.resolvedAPIKey != ""
}

// NewDefaultConfig creates a new configuration with sensible defaults
func NewDefaultConfig() *Config {
	return &Config{
		Version:      ConfigVersion,
		OutputFormat: FormatHuman,
		ColorEnabled: true,
		NoBanner:     false,
		Providers:    []*Provider{},
	}
}
