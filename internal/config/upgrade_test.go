package config

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUpgrade_RefreshesUncustomisedRegistryDefaults(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{
		{Name: "kimi", Type: ProviderTypeBuiltin, DisplayName: "Kimi", Description: "Kimi K2.5", BaseURL: "https://api.kimi.com/coding/", DefaultModel: "kimi-k2.5", ModelMappings: map[string]string{"small": "kimi-k2.5"}},
		{Name: "zai", Type: ProviderTypeBuiltin, Description: "Z.AI International (GLM-5)", BaseURL: "https://api.z.ai/api/anthropic", DefaultModel: "glm-5", ModelMappings: map[string]string{"haiku": "glm-5", "sonnet": "glm-5", "opus": "glm-5"}},
	}}

	notes := Upgrade(c)

	if c.Version != ConfigVersion {
		t.Errorf("Version = %q, want %q", c.Version, ConfigVersion)
	}
	kimi := c.GetProvider("kimi")
	if kimi.DefaultModel != "k3.1-pro" || kimi.KeyEnvVar != "ANTHROPIC_API_KEY" || kimi.DisplayName != "Kimi Code" || kimi.Description != "Kimi Code (K3.1 Pro)" {
		t.Errorf("kimi not refreshed: %+v", kimi)
	}
	// The China host a key was issued for is kept, with a note
	if kimi.BaseURL != "https://api.kimi.com/coding/" {
		t.Errorf("kimi base_url rewritten to %q", kimi.BaseURL)
	}
	for _, want := range []string{"China endpoint", "answer Yes"} {
		if !slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, want) }) {
			t.Errorf("no note mentioning %q: %v", want, notes)
		}
	}
	if len(kimi.ModelMappings) != 0 {
		t.Errorf("kimi mappings = %v, want none (legacy small mapping replaced)", kimi.ModelMappings)
	}
	zai := c.GetProvider("zai")
	if zai.DefaultModel != "glm-5.4[1m]" || zai.Description != "Z.AI International (GLM-5.4)" || !maps.Equal(zai.ModelMappings, map[string]string{"haiku": "glm-5.3-flash[1m]"}) {
		t.Errorf("zai not refreshed: %+v", zai)
	}
	if len(notes) < 5 {
		t.Errorf("expected a note per change, got %d: %v", len(notes), notes)
	}
	if err := c.Validate(); err != nil {
		t.Errorf("upgraded config invalid: %v", err)
	}
}

func TestUpgrade_KeepsCustomisedValues(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{
		{Name: "kimi", Type: ProviderTypeBuiltin, BaseURL: "https://proxy.example.com", DefaultModel: "my-model", ModelMappings: map[string]string{"opus": "x"}},
		// A custom provider that happens to reuse a built-in name is not touched.
		{Name: "llamacpp", Type: ProviderTypeCustom, BaseURL: "http://localhost:8000", APIType: APITypeAnthropic},
	}}

	Upgrade(c)

	kimi := c.GetProvider("kimi")
	if kimi.BaseURL != "https://proxy.example.com" || kimi.DefaultModel != "my-model" || !maps.Equal(kimi.ModelMappings, map[string]string{"opus": "x"}) {
		t.Errorf("customised kimi values changed: %+v", kimi)
	}
	if got := c.GetProvider("llamacpp").BaseURL; got != "http://localhost:8000" {
		t.Errorf("custom llamacpp BaseURL changed to %q", got)
	}
}

func TestUpgrade_RenamesSmallTier(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{
		{Name: "a", Type: ProviderTypeBuiltin, BaseURL: "https://a", ModelMappings: map[string]string{"small": "fast"}},
		{Name: "b", Type: ProviderTypeBuiltin, BaseURL: "https://b", ModelMappings: map[string]string{"small": "fast", "haiku": "keep"}},
	}}

	Upgrade(c)

	if got := c.GetProvider("a").ModelMappings; !maps.Equal(got, map[string]string{"haiku": "fast"}) {
		t.Errorf("a mappings = %v", got)
	}
	if got := c.GetProvider("b").ModelMappings; !maps.Equal(got, map[string]string{"haiku": "keep"}) {
		t.Errorf("b mappings = %v", got)
	}
}

func TestUpgrade_WarnsAboutOpenAIProviders(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{
		{Name: "nvidia", Type: ProviderTypeCustom, APIType: APITypeOpenAI, BaseURL: "https://integrate.api.nvidia.com/v1"},
	}}

	notes := Upgrade(c)

	if !slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, "nvidia") && strings.Contains(n, "OpenAI") }) {
		t.Errorf("no OpenAI warning in notes: %v", notes)
	}
}

func TestUpgrade_SkipsCurrentAndNewerVersions(t *testing.T) {
	for _, v := range []string{ConfigVersion, "9.9"} {
		c := &Config{Version: v, Providers: []*Provider{
			{Name: "llamacpp", Type: ProviderTypeLocal, BaseURL: "http://localhost:8000"},
		}}
		if notes := Upgrade(c); notes != nil {
			t.Errorf("version %s: unexpected notes %v", v, notes)
		}
		if c.Version != v || c.GetProvider("llamacpp").BaseURL != "http://localhost:8000" {
			t.Errorf("version %s: config modified", v)
		}
	}
}

func TestManagerLoad_UpgradesAndBacksUpOldConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	old := "version: \"1.0\"\noutput_format: human\nproviders:\n  - name: llamacpp\n    type: local\n    base_url: http://localhost:8000\n  - name: kimi\n    type: builtin\n    base_url: https://api.kimi.com/coding/\n    model_mappings:\n      small: kimi-k2.5\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}

	m, err := NewManagerWithPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	res := m.Upgrade()
	if res == nil || res.From != "1.0" || res.To != ConfigVersion || len(res.Notes) == 0 {
		t.Fatalf("Upgrade() = %+v", res)
	}
	backup, err := os.ReadFile(res.Backup)
	if err != nil || string(backup) != old {
		t.Errorf("backup missing or altered: %v", err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"version: \"" + ConfigVersion + "\"", "localhost:8000", "ANTHROPIC_API_KEY"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("saved config missing %q:\n%s", want, saved)
		}
	}
	if strings.Contains(string(saved), "small") {
		t.Errorf("saved config still has small mapping:\n%s", saved)
	}

	// A second load is a no-op.
	m2, _ := NewManagerWithPath(path)
	if err := m2.Load(); err != nil {
		t.Fatal(err)
	}
	if m2.Upgrade() != nil {
		t.Errorf("second Load upgraded again: %+v", m2.Upgrade())
	}
}

func TestValidate_RejectsUnknownTiersAndBadEnv(t *testing.T) {
	cases := map[string]Provider{
		"unknown mapping tier": {ModelMappings: map[string]string{"small": "x"}},
		"subagent name":        {ModelNames: map[string]string{"subagent": "x"}},
		"env name with =":      {Env: map[string]string{"A=B": "x"}},
		"env name with shell":  {Env: map[string]string{"A;id>/tmp/x;B": "x"}},
		"env name with hyphen": {Env: map[string]string{"MY-VAR": "x"}},
		"env name with digit":  {Env: map[string]string{"1VAR": "x"}},
	}
	for name, p := range cases {
		p.Name, p.Type, p.BaseURL = "p", ProviderTypeBuiltin, "https://x"
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	ok := Provider{Name: "p", Type: ProviderTypeBuiltin, BaseURL: "https://x",
		ModelMappings: map[string]string{"opus": "a", "sonnet": "b", "haiku": "c", "fable": "d", "subagent": "e"},
		ModelNames:    map[string]string{"opus": "A", "fable": "D"},
		Env:           map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "max"},
	}
	if err := ok.Validate(); err != nil {
		t.Errorf("valid provider rejected: %v", err)
	}
}

func TestUpgrade_KeepsLlamaCppPortButSaysSo(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{{Name: "llamacpp", Type: ProviderTypeLocal, BaseURL: "http://localhost:8000"}}}

	notes := Upgrade(c)

	if got := c.GetProvider("llamacpp").BaseURL; got != "http://localhost:8000" {
		t.Errorf("BaseURL rewritten to %q; it points at the user's own server", got)
	}
	if !slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, "9931") }) {
		t.Errorf("no port advisory in notes: %v", notes)
	}
}

func TestUpgrade_DropsUnknownTierKeys(t *testing.T) {
	c := &Config{Version: "1.0", Providers: []*Provider{
		{Name: "a", Type: ProviderTypeBuiltin, BaseURL: "https://a", ModelMappings: map[string]string{"default": "x", "opus": "o"}},
	}}

	notes := Upgrade(c)

	if got := c.GetProvider("a").ModelMappings; !maps.Equal(got, map[string]string{"opus": "o"}) {
		t.Errorf("mappings = %v", got)
	}
	if !slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, "default") }) {
		t.Errorf("no note for dropped key: %v", notes)
	}
	if err := c.Validate(); err != nil {
		t.Errorf("upgraded config invalid: %v", err)
	}
}

func TestManagerLoad_UpgradesFileWithoutVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	old := "providers:\n  - name: kimi\n    type: builtin\n    base_url: https://api.kimi.com/coding/\n    model_mappings:\n      small: kimi-k2.5\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ := NewManagerWithPath(path)
	if err := m.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if u := m.Upgrade(); u == nil || u.From != "1.0" {
		t.Fatalf("Upgrade() = %+v, want an upgrade from 1.0", u)
	}
	if got := m.Get().GetProvider("kimi").KeyEnvVar; got != "ANTHROPIC_API_KEY" {
		t.Errorf("KeyEnvVar = %q", got)
	}
}

func TestManagerLoad_ReadOnlyConfigStillUpgradesInMemory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	old := "version: \"1.0\"\nproviders:\n  - name: kimi\n    type: builtin\n    base_url: https://api.kimi.com/coding/\n    model_mappings:\n      small: kimi-k2.5\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })

	m, _ := NewManagerWithPath(path)
	if err := m.Load(); err != nil {
		t.Fatalf("Load failed on a read-only config dir: %v", err)
	}
	u := m.Upgrade()
	if u == nil || u.SaveErr == nil || u.Backup != "" {
		t.Fatalf("Upgrade() = %+v, want SaveErr set and no backup", u)
	}
	if got := m.Get().GetProvider("kimi").KeyEnvVar; got != "ANTHROPIC_API_KEY" {
		t.Errorf("in-memory upgrade not applied: KeyEnvVar = %q", got)
	}
	if data, _ := os.ReadFile(path); string(data) != old {
		t.Error("read-only config was modified")
	}
}

func TestSave_DoesNotRestoreRemovedDefaultProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := "version: \"" + ConfigVersion + "\"\ndefault_provider: gw\nproviders:\n  - {name: gw, type: custom, base_url: https://gw}\n  - {name: gw2, type: custom, base_url: https://gw2}\n"
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SKINT_DEFAULT_PROVIDER", "gw2")
	m, _ := NewManagerWithPath(path)
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}

	m.Get().RemoveProvider("gw")
	if err := m.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	t.Setenv("SKINT_DEFAULT_PROVIDER", "")
	m2, _ := NewManagerWithPath(path)
	if err := m2.Load(); err != nil {
		t.Fatalf("saved config does not load: %v", err)
	}
	if got := m2.Get().DefaultProvider; got != "" {
		t.Errorf("saved default_provider = %q, want empty (the env override must not persist)", got)
	}
}
