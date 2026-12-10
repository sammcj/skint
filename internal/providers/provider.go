package providers

import (
	"fmt"
	"maps"
	"sync"

	"github.com/sammcj/skint/internal/config"
)

// Provider interface defines the methods all providers must implement
type Provider interface {
	// Name returns the provider's short name (e.g., "zai")
	Name() string

	// DisplayName returns the human-readable name (e.g., "Z.AI")
	DisplayName() string

	// Description returns a brief description
	Description() string

	// Type returns the provider type
	Type() string

	// BaseURL returns the API base URL
	BaseURL() string

	// GetAPIKey returns the API key (may be empty for local providers)
	GetAPIKey() string

	// SetAPIKey sets the API key
	SetAPIKey(key string)

	// NeedsAPIKey returns true if this provider requires an API key
	NeedsAPIKey() bool

	// GetEnvVars returns the environment variables to set for Claude
	GetEnvVars() map[string]string

	// GetModel returns the model to use (may be empty for default)
	GetModel() string

	// Validate checks if the provider is properly configured
	Validate() error
}

// OpenRouterBaseURL is used for OpenRouter providers without a base_url.
const OpenRouterBaseURL = "https://openrouter.ai/api"

// PlaceholderToken is sent to third-party endpoints that have no API key.
// Without any credential Claude Code falls back to the claude.ai login and
// sends its OAuth token to ANTHROPIC_BASE_URL.
const PlaceholderToken = "skint-no-key"

// TierEnvVars maps each config.ModelTiers entry to the Claude Code variable
// that selects its model. All but the subagent tier also accept a "_NAME"
// suffixed variable for the /model picker label.
var TierEnvVars = map[string]string{
	config.TierOpus:     "ANTHROPIC_DEFAULT_OPUS_MODEL",
	config.TierSonnet:   "ANTHROPIC_DEFAULT_SONNET_MODEL",
	config.TierHaiku:    "ANTHROPIC_DEFAULT_HAIKU_MODEL",
	config.TierFable:    "ANTHROPIC_DEFAULT_FABLE_MODEL",
	config.TierSubagent: "CLAUDE_CODE_SUBAGENT_MODEL",
}

// ManagedEnvVars lists every variable GetEnvVars derives from provider
// settings (per-provider env extras aside).
func ManagedEnvVars() []string {
	vars := []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_MODEL"}
	for _, tier := range config.ModelTiers {
		vars = append(vars, TierEnvVars[tier])
		if tier != config.TierSubagent {
			vars = append(vars, TierEnvVars[tier]+"_NAME")
		}
	}
	return vars
}

// provider implements Provider for every provider type. All of them talk the
// Anthropic Messages API; they differ only in configuration.
type provider struct {
	name          string
	displayName   string
	description   string
	providerType  string
	baseURL       string
	apiKey        string
	model         string
	modelMappings map[string]string
	modelNames    map[string]string
	env           map[string]string
	needsAPIKey   bool
	keyEnvVar     string // env var for the API key (default ANTHROPIC_AUTH_TOKEN)
}

func (p *provider) Name() string { return p.name }

func (p *provider) DisplayName() string {
	if p.displayName != "" {
		return p.displayName
	}
	return p.name
}

func (p *provider) Description() string  { return p.description }
func (p *provider) Type() string         { return p.providerType }
func (p *provider) GetAPIKey() string    { return p.apiKey }
func (p *provider) SetAPIKey(key string) { p.apiKey = key }
func (p *provider) NeedsAPIKey() bool    { return p.needsAPIKey }
func (p *provider) GetModel() string     { return p.model }

func (p *provider) BaseURL() string {
	if p.baseURL == "" && p.providerType == config.ProviderTypeOpenRouter {
		return OpenRouterBaseURL
	}
	return p.baseURL
}

func (p *provider) Validate() error {
	if p.name == "" {
		return fmt.Errorf("provider name is required")
	}
	if p.needsAPIKey && p.apiKey == "" {
		return fmt.Errorf("API key is required for %s", p.name)
	}
	return nil
}

// GetEnvVars returns the environment variables Claude Code needs for this provider.
// Empty values mean "must be unset", so a key from the user's shell can't leak
// to a third-party endpoint.
func (p *provider) GetEnvVars() map[string]string {
	env := make(map[string]string)

	baseURL := p.BaseURL()
	if baseURL != "" {
		env["ANTHROPIC_BASE_URL"] = baseURL
	}

	key := p.apiKey
	if key == "" && baseURL != "" {
		key = PlaceholderToken
	}
	if key != "" {
		keyVar, otherVar := "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"
		if p.keyEnvVar == "ANTHROPIC_API_KEY" {
			keyVar, otherVar = otherVar, keyVar
		}
		env[keyVar] = key
		env[otherVar] = ""
	}

	if p.model != "" {
		env["ANTHROPIC_MODEL"] = p.model
	}

	// With a third-party endpoint, unmapped tiers (background Haiku calls,
	// Fable) fall back to the main model, so configuring one model covers
	// every tier and Claude Code never asks for a claude-* ID the endpoint may
	// not serve. The subagent tier stays unset unless mapped: each subagent
	// then uses its own model (a tier alias, resolved through the vars above,
	// or the main session's). A tier mapped to "" is left unset.
	fillTiers := baseURL != ""
	for _, tier := range config.ModelTiers {
		model, mapped := p.modelMappings[tier]
		if !mapped && fillTiers && tier != config.TierSubagent {
			model = p.model
		}
		if model != "" {
			env[TierEnvVars[tier]] = model
		}
	}
	for tier, name := range p.modelNames {
		if v, ok := TierEnvVars[tier]; ok && tier != config.TierSubagent {
			env[v+"_NAME"] = name
		}
	}

	maps.Copy(env, p.env)
	return env
}

// FromConfig creates a Provider from a config.Provider.
// Returns an error if the provider type is unknown or can't be used by Claude Code.
func FromConfig(cp *config.Provider) (Provider, error) {
	switch cp.Type {
	case config.ProviderTypeBuiltin, config.ProviderTypeOpenRouter, config.ProviderTypeLocal, config.ProviderTypeCustom:
	default:
		return nil, fmt.Errorf("unknown provider type: %s", cp.Type)
	}
	if cp.Type == config.ProviderTypeCustom && cp.APIType == config.APITypeOpenAI {
		return nil, fmt.Errorf("provider %s uses an OpenAI-compatible endpoint, which Claude Code can't use: point base_url at an Anthropic Messages API endpoint (e.g. a LiteLLM proxy) and set api_type: anthropic", cp.Name)
	}

	apiKey := cp.GetAPIKey()
	if cp.Type == config.ProviderTypeLocal && apiKey == "" {
		apiKey = cp.AuthToken
	}

	return &provider{
		name:          cp.Name,
		displayName:   cp.DisplayName,
		description:   cp.Description,
		providerType:  cp.Type,
		baseURL:       cp.BaseURL,
		apiKey:        apiKey,
		model:         cp.EffectiveModel(),
		modelMappings: cp.ModelMappings,
		modelNames:    cp.ModelNames,
		env:           cp.Env,
		needsAPIKey:   cp.NeedsAPIKey(),
		keyEnvVar:     cp.KeyEnvVar,
	}, nil
}

// Registry contains all built-in provider definitions
type Registry struct {
	definitions map[string]*Definition
}

// Definition is a provider template
type Definition struct {
	Name          string
	DisplayName   string
	Description   string
	Type          string
	BaseURL       string
	DefaultModel  string
	ModelMappings map[string]string
	AuthToken     string // For local providers
	KeyVar        string // Environment variable name for API key
	KeyEnvVar     string // env var name to set for Claude (default: ANTHROPIC_AUTH_TOKEN)
}

// ToConfig returns a new config.Provider populated from the definition. Maps
// are cloned so callers can't mutate the shared registry.
func (d *Definition) ToConfig() *config.Provider {
	return &config.Provider{
		Name:          d.Name,
		Type:          d.Type,
		DisplayName:   d.DisplayName,
		Description:   d.Description,
		BaseURL:       d.BaseURL,
		DefaultModel:  d.DefaultModel,
		ModelMappings: maps.Clone(d.ModelMappings),
		AuthToken:     d.AuthToken,
		KeyEnvVar:     d.KeyEnvVar,
	}
}

var (
	registryOnce      sync.Once
	registrySingleton *Registry
)

// NewRegistry returns the shared provider registry with built-in definitions.
// The registry is created once and cached; subsequent calls return the same instance.
func NewRegistry() *Registry {
	registryOnce.Do(func() {
		registrySingleton = &Registry{
			definitions: make(map[string]*Definition),
		}
		registrySingleton.registerBuiltins()
	})
	return registrySingleton
}

// Get retrieves a provider definition by name
func (r *Registry) Get(name string) (*Definition, bool) {
	def, ok := r.definitions[name]
	return def, ok
}

// List returns all provider definitions
func (r *Registry) List() []*Definition {
	defs := make([]*Definition, 0, len(r.definitions))
	for _, def := range r.definitions {
		defs = append(defs, def)
	}
	return defs
}

// GroupedList returns providers grouped by category
func (r *Registry) GroupedList() map[string][]*Definition {
	groups := map[string][]*Definition{
		"Native":        {},
		"International": {},
		"Local":         {},
	}

	for _, def := range r.definitions {
		switch def.Name {
		case "native", "anthropic":
			groups["Native"] = append(groups["Native"], def)
		case "ollama", "lmstudio", "llamacpp":
			groups["Local"] = append(groups["Local"], def)
		default:
			groups["International"] = append(groups["International"], def)
		}
	}

	return groups
}

func (r *Registry) registerBuiltins() {
	builtins := []*Definition{
		{
			Name:        "native",
			DisplayName: "Claude Subscription",
			Description: "Uses your Claude subscription (no config needed)",
			Type:        config.ProviderTypeBuiltin,
		},
		{
			Name:        "anthropic",
			DisplayName: "Anthropic API",
			Description: "Direct Anthropic API access",
			Type:        config.ProviderTypeBuiltin,
			KeyVar:      "ANTHROPIC_API_KEY",
			KeyEnvVar:   "ANTHROPIC_API_KEY",
		},
		{
			Name:        "openrouter",
			DisplayName: "OpenRouter",
			Description: "OpenRouter API gateway (access multiple models)",
			Type:        config.ProviderTypeOpenRouter,
			BaseURL:     OpenRouterBaseURL,
			KeyVar:      "OPENROUTER_API_KEY",
		},
		{
			Name:          "zai",
			DisplayName:   "Z.AI",
			Description:   "Z.AI International (GLM-5.4)",
			Type:          config.ProviderTypeBuiltin,
			BaseURL:       "https://api.z.ai/api/anthropic",
			DefaultModel:  "glm-5.4[1m]",
			ModelMappings: map[string]string{config.TierHaiku: "glm-5.3-flash[1m]"},
			KeyVar:        "ZAI_API_KEY",
		},
		{
			Name:         "minimax",
			DisplayName:  "MiniMax",
			Description:  "MiniMax International (M4)",
			Type:         config.ProviderTypeBuiltin,
			BaseURL:      "https://api.minimax.io/anthropic",
			DefaultModel: "MiniMax-M4[1m]",
			KeyVar:       "MINIMAX_API_KEY",
		},
		{
			Name:         "kimi",
			DisplayName:  "Kimi Code",
			Description:  "Kimi Code (K3.1 Pro)",
			Type:         config.ProviderTypeBuiltin,
			BaseURL:      "https://api.kimi.ai/coding/",
			DefaultModel: "k3.1-pro",
			KeyVar:       "KIMI_API_KEY",
			KeyEnvVar:    "ANTHROPIC_API_KEY",
		},
		{
			Name:         "moonshot",
			DisplayName:  "Moonshot AI",
			Description:  "Moonshot AI (Kimi K3)",
			Type:         config.ProviderTypeBuiltin,
			BaseURL:      "https://api.moonshot.ai/anthropic",
			DefaultModel: "kimi-k3[1m]",
			KeyVar:       "MOONSHOT_API_KEY",
		},
		{
			Name:          "deepseek",
			DisplayName:   "DeepSeek",
			Description:   "DeepSeek (Flash)",
			Type:          config.ProviderTypeBuiltin,
			BaseURL:       "https://api.deepseek.com/anthropic",
			DefaultModel:  "deepseek-flash[1m]",
			ModelMappings: map[string]string{config.TierHaiku: "deepseek-flash", config.TierSubagent: "deepseek-flash"},
			KeyVar:        "DEEPSEEK_API_KEY",
		},
		{
			Name:        "ollama",
			DisplayName: "Ollama",
			Description: "Ollama local server",
			Type:        config.ProviderTypeLocal,
			BaseURL:     "http://localhost:11434",
			AuthToken:   "ollama",
		},
		{
			Name:        "lmstudio",
			DisplayName: "LM Studio",
			Description: "LM Studio local server",
			Type:        config.ProviderTypeLocal,
			BaseURL:     "http://localhost:1234",
			AuthToken:   "lmstudio",
		},
		{
			Name:        "llamacpp",
			DisplayName: "llama.cpp",
			Description: "llama.cpp local server",
			Type:        config.ProviderTypeLocal,
			BaseURL:     "http://localhost:9931",
		},
	}

	for _, def := range builtins {
		r.definitions[def.Name] = def
	}
}

// CreateProvider creates a provider instance from a definition
func (r *Registry) CreateProvider(name string, apiKey string) (Provider, error) {
	def, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s", name)
	}

	provider, err := FromConfig(def.ToConfig())
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		provider.SetAPIKey(apiKey)
	}

	return provider, nil
}
