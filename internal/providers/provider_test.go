package providers

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sammcj/skint/internal/config"
)

// envFor builds a provider from cp (with an optional resolved key) and returns its env.
func envFor(t *testing.T, cp *config.Provider, key string) map[string]string {
	t.Helper()
	if key != "" {
		cp.SetResolvedAPIKey(key)
	}
	p, err := FromConfig(cp)
	if err != nil {
		t.Fatalf("FromConfig: %v", err)
	}
	return p.GetEnvVars()
}

func assertEnvVars(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		for k, v := range want {
			if g, ok := got[k]; !ok || g != v {
				t.Errorf("%s = %q (present=%v), want %q", k, g, ok, v)
			}
		}
		for k, v := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("unexpected %s = %q", k, v)
			}
		}
	}
}

// allTiers returns the tier model vars a provider fills from its main model
// (all but subagent) set to model.
func allTiers(model string) map[string]string {
	m := map[string]string{}
	for tier, v := range TierEnvVars {
		if tier != config.TierSubagent {
			m[v] = model
		}
	}
	return m
}

func with(base map[string]string, extra map[string]string) map[string]string {
	out := maps.Clone(base)
	maps.Copy(out, extra)
	return out
}

func TestGetEnvVars(t *testing.T) {
	tests := []struct {
		name string
		cp   *config.Provider
		key  string
		want map[string]string
	}{
		{
			name: "builtin: explicit mappings win, unmapped tiers fall back to model",
			cp: &config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://z", DefaultModel: "big",
				ModelMappings: map[string]string{"haiku": "small", "subagent": "sub"}},
			key: "tok",
			want: map[string]string{
				"ANTHROPIC_BASE_URL": "https://z", "ANTHROPIC_AUTH_TOKEN": "tok", "ANTHROPIC_API_KEY": "", "ANTHROPIC_MODEL": "big",
				"ANTHROPIC_DEFAULT_OPUS_MODEL": "big", "ANTHROPIC_DEFAULT_SONNET_MODEL": "big", "ANTHROPIC_DEFAULT_FABLE_MODEL": "big",
				"ANTHROPIC_DEFAULT_HAIKU_MODEL": "small", "CLAUDE_CODE_SUBAGENT_MODEL": "sub",
			},
		},
		{
			name: "builtin with key_env_var ANTHROPIC_API_KEY blanks the auth token",
			cp:   &config.Provider{Name: "kimi", Type: config.ProviderTypeBuiltin, BaseURL: "https://k", KeyEnvVar: "ANTHROPIC_API_KEY", DefaultModel: "m"},
			key:  "sk",
			want: with(allTiers("m"), map[string]string{"ANTHROPIC_BASE_URL": "https://k", "ANTHROPIC_API_KEY": "sk", "ANTHROPIC_AUTH_TOKEN": "", "ANTHROPIC_MODEL": "m"}),
		},
		{
			name: "anthropic direct: no base URL, so tiers keep Claude Code's defaults",
			cp:   &config.Provider{Name: "anthropic", Type: config.ProviderTypeBuiltin, KeyEnvVar: "ANTHROPIC_API_KEY", Model: "claude-x"},
			key:  "sk-ant",
			want: map[string]string{"ANTHROPIC_API_KEY": "sk-ant", "ANTHROPIC_AUTH_TOKEN": "", "ANTHROPIC_MODEL": "claude-x"},
		},
		{
			name: "openrouter defaults its base URL and fills tiers from model",
			cp:   &config.Provider{Name: "or", Type: config.ProviderTypeOpenRouter, Model: "openai/gpt-5"},
			key:  "sk-or",
			want: with(allTiers("openai/gpt-5"), map[string]string{"ANTHROPIC_BASE_URL": OpenRouterBaseURL, "ANTHROPIC_AUTH_TOKEN": "sk-or", "ANTHROPIC_API_KEY": "", "ANTHROPIC_MODEL": "openai/gpt-5"}),
		},
		{
			name: "openrouter honours a configured base URL",
			cp:   &config.Provider{Name: "or", Type: config.ProviderTypeOpenRouter, BaseURL: "https://proxy/api"},
			key:  "sk-or",
			want: map[string]string{"ANTHROPIC_BASE_URL": "https://proxy/api", "ANTHROPIC_AUTH_TOKEN": "sk-or", "ANTHROPIC_API_KEY": ""},
		},
		{
			name: "local uses its auth token",
			cp:   &config.Provider{Name: "ollama", Type: config.ProviderTypeLocal, BaseURL: "http://localhost:11434", AuthToken: "ollama", Model: "qwen3"},
			want: with(allTiers("qwen3"), map[string]string{"ANTHROPIC_BASE_URL": "http://localhost:11434", "ANTHROPIC_AUTH_TOKEN": "ollama", "ANTHROPIC_API_KEY": "", "ANTHROPIC_MODEL": "qwen3"}),
		},
		{
			name: "local without a token gets a placeholder so the claude.ai OAuth token isn't sent",
			cp:   &config.Provider{Name: "llamacpp", Type: config.ProviderTypeLocal, BaseURL: "http://localhost:9931"},
			want: map[string]string{"ANTHROPIC_BASE_URL": "http://localhost:9931", "ANTHROPIC_AUTH_TOKEN": PlaceholderToken, "ANTHROPIC_API_KEY": ""},
		},
		{
			name: "custom without a key gets a placeholder",
			cp:   &config.Provider{Name: "proxy", Type: config.ProviderTypeCustom, APIType: config.APITypeAnthropic, BaseURL: "https://p"},
			want: map[string]string{"ANTHROPIC_BASE_URL": "https://p", "ANTHROPIC_AUTH_TOKEN": PlaceholderToken, "ANTHROPIC_API_KEY": ""},
		},
		{
			name: "custom with key blanks ANTHROPIC_API_KEY",
			cp:   &config.Provider{Name: "proxy", Type: config.ProviderTypeCustom, BaseURL: "https://p"},
			key:  "k",
			want: map[string]string{"ANTHROPIC_BASE_URL": "https://p", "ANTHROPIC_AUTH_TOKEN": "k", "ANTHROPIC_API_KEY": ""},
		},
		{
			name: "custom gateway: unmapped tiers but subagent use the main model, mapped ones keep theirs",
			cp: &config.Provider{Name: "gw", Type: config.ProviderTypeCustom, BaseURL: "https://gw", Model: "claude-opus-latest",
				ModelMappings: map[string]string{"haiku": "claude-haiku-latest"}},
			key: "k",
			want: map[string]string{"ANTHROPIC_BASE_URL": "https://gw", "ANTHROPIC_AUTH_TOKEN": "k", "ANTHROPIC_API_KEY": "",
				"ANTHROPIC_MODEL": "claude-opus-latest", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "claude-haiku-latest",
				"ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-latest", "ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-opus-latest",
				"ANTHROPIC_DEFAULT_FABLE_MODEL": "claude-opus-latest"},
		},
		{
			name: "an empty mapping leaves its tier unset; a mapped subagent is set",
			cp: &config.Provider{Name: "gw", Type: config.ProviderTypeCustom, BaseURL: "https://gw", Model: "m",
				ModelMappings: map[string]string{"haiku": "", "subagent": "m"}},
			key: "k",
			want: map[string]string{"ANTHROPIC_BASE_URL": "https://gw", "ANTHROPIC_AUTH_TOKEN": "k", "ANTHROPIC_API_KEY": "",
				"ANTHROPIC_MODEL": "m", "ANTHROPIC_DEFAULT_OPUS_MODEL": "m", "ANTHROPIC_DEFAULT_SONNET_MODEL": "m",
				"ANTHROPIC_DEFAULT_FABLE_MODEL": "m", "CLAUDE_CODE_SUBAGENT_MODEL": "m"},
		},
		{
			name: "model names set _NAME vars and env extras apply last",
			cp: &config.Provider{Name: "c", Type: config.ProviderTypeCustom, BaseURL: "https://p",
				ModelMappings: map[string]string{"opus": "o"},
				ModelNames:    map[string]string{"opus": "Big One", "fable": "Story"},
				Env:           map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "max", "ANTHROPIC_DEFAULT_OPUS_MODEL": "override"}},
			key: "k",
			want: map[string]string{
				"ANTHROPIC_BASE_URL": "https://p", "ANTHROPIC_AUTH_TOKEN": "k", "ANTHROPIC_API_KEY": "",
				"ANTHROPIC_DEFAULT_OPUS_MODEL": "override", "ANTHROPIC_DEFAULT_OPUS_MODEL_NAME": "Big One",
				"ANTHROPIC_DEFAULT_FABLE_MODEL_NAME": "Story", "CLAUDE_CODE_EFFORT_LEVEL": "max",
			},
		},
		{
			name: "native sets nothing",
			cp:   &config.Provider{Name: "native", Type: config.ProviderTypeBuiltin},
			want: map[string]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEnvVars(t, envFor(t, tc.cp, tc.key), tc.want)
		})
	}
}

func TestFromConfig_RejectsOpenAIAndUnknownTypes(t *testing.T) {
	_, err := FromConfig(&config.Provider{Name: "nvidia", Type: config.ProviderTypeCustom, APIType: config.APITypeOpenAI, BaseURL: "https://x/v1"})
	if err == nil || !strings.Contains(err.Error(), "OpenAI") {
		t.Errorf("openai custom provider: err = %v", err)
	}
	if _, err := FromConfig(&config.Provider{Name: "x", Type: "bogus"}); err == nil {
		t.Error("unknown type accepted")
	}
}

func TestValidate_KeyRequirements(t *testing.T) {
	cases := []struct {
		cp      *config.Provider
		wantErr bool
	}{
		{&config.Provider{Name: "native", Type: config.ProviderTypeBuiltin}, false},
		{&config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://z"}, true},
		{&config.Provider{Name: "ollama", Type: config.ProviderTypeLocal, BaseURL: "http://l"}, false},
		{&config.Provider{Name: "proxy", Type: config.ProviderTypeCustom, BaseURL: "https://p"}, false},
	}
	for _, tc := range cases {
		p, err := FromConfig(tc.cp)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Validate(); (err != nil) != tc.wantErr {
			t.Errorf("%s: Validate() = %v, wantErr %v", tc.cp.Name, err, tc.wantErr)
		}
	}
}

func TestManagedEnvVars_CoversEveryDerivedVar(t *testing.T) {
	managed := ManagedEnvVars()
	cp := &config.Provider{Name: "c", Type: config.ProviderTypeCustom, BaseURL: "https://p", Model: "m",
		ModelNames: map[string]string{"opus": "a", "sonnet": "b", "haiku": "c", "fable": "d"}}
	for k := range envFor(t, cp, "k") {
		if !slices.Contains(managed, k) {
			t.Errorf("GetEnvVars sets %s, which ManagedEnvVars omits", k)
		}
	}
}

func TestRegistry_DefinitionsAreLaunchable(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.Get("nvidia"); ok {
		t.Error("nvidia (OpenAI-only) should not be in the registry")
	}
	for _, def := range r.List() {
		cp := def.ToConfig()
		if err := cp.Validate(); err != nil {
			t.Errorf("%s: invalid definition: %v", def.Name, err)
		}
		if _, err := FromConfig(cp); err != nil {
			t.Errorf("%s: %v", def.Name, err)
		}
	}
}

func TestDefinitionToConfig_ClonesMappings(t *testing.T) {
	def, _ := NewRegistry().Get("zai")
	cp := def.ToConfig()
	cp.ModelMappings["haiku"] = "mutated"
	if def.ModelMappings["haiku"] == "mutated" {
		t.Error("ToConfig shares the registry's ModelMappings map")
	}
}

func TestRegistry_LlamaCppDefaultPort(t *testing.T) {
	def, ok := NewRegistry().Get("llamacpp")
	if !ok {
		t.Fatal("llamacpp missing from registry")
	}
	// llama-server's documented default port (tools/server/README.md)
	if want := "http://localhost:9931"; def.BaseURL != want {
		t.Errorf("BaseURL = %q, want %q", def.BaseURL, want)
	}
}

// The config upgrade rewrites stale defaults to the values in DefaultsUpgrades;
// those must stay in step with the registry or upgraded configs drift from new ones.
func TestDefaultsUpgrades_MatchRegistry(t *testing.T) {
	r := NewRegistry()
	for name, u := range config.DefaultsUpgrades {
		def, ok := r.Get(name)
		if !ok {
			t.Errorf("%s: in DefaultsUpgrades but not the registry", name)
			continue
		}
		if u.Type != def.Type {
			t.Errorf("%s: type %q, registry %q", name, u.Type, def.Type)
		}
		check := func(field string, s config.StringUpgrade, want string) {
			if s.Old != nil && s.New != want {
				t.Errorf("%s: %s upgrades to %q, registry has %q", name, field, s.New, want)
			}
		}
		check("display_name", u.DisplayName, def.DisplayName)
		check("description", u.Description, def.Description)
		check("base_url", u.BaseURL, def.BaseURL)
		check("default_model", u.DefaultModel, def.DefaultModel)
		check("key_env_var", u.KeyEnvVar, def.KeyEnvVar)
		if u.ModelMappings.Old != nil && !maps.Equal(u.ModelMappings.New, def.ModelMappings) {
			t.Errorf("%s: model_mappings upgrade to %v, registry has %v", name, u.ModelMappings.New, def.ModelMappings)
		}
	}
}
