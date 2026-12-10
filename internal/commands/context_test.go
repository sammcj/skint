package commands

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/secrets"
)

func TestClaudeArgsOrder(t *testing.T) {
	tests := []struct {
		name       string
		claudeArgs []string
		extraArgs  []string
		trailing   []string
		want       []string
	}{
		{
			name:       "claude_args, then passthrough, then trailing",
			claudeArgs: []string{"--verbose"},
			extraArgs:  []string{"--resume", "abc-123"},
			trailing:   []string{"--model", "x"},
			want:       []string{"--verbose", "--resume", "abc-123", "--model", "x"},
		},
		{
			name:      "no config args with extra args",
			extraArgs: []string{"--continue"},
			want:      []string{"--continue"},
		},
		{
			name:       "config args only",
			claudeArgs: []string{"--verbose"},
			want:       []string{"--verbose"},
		},
		{
			name: "all empty",
			want: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cc := &CmdContext{Cfg: &config.Config{ClaudeArgs: tc.claudeArgs}, ClaudeExtraArgs: tc.extraArgs}
			got := cc.claudeArgs(tc.trailing)
			if !slices.Equal(got, tc.want) {
				t.Errorf("claudeArgs = %v, want %v", got, tc.want)
			}
			if len(tc.claudeArgs) > 0 && &got[0] == &cc.Cfg.ClaudeArgs[0] {
				t.Error("claudeArgs must not alias cfg.ClaudeArgs")
			}
		})
	}
}

func TestBinDirPrefersFlag(t *testing.T) {
	t.Setenv("SKINT_BIN", "/from/env")
	cc := &CmdContext{}
	if got, _ := cc.binDir(); got != "/from/env" {
		t.Errorf("binDir without flag = %q, want SKINT_BIN", got)
	}
	cc.BinDir = "/from/flag"
	if got, _ := cc.binDir(); got != "/from/flag" {
		t.Errorf("binDir with --bin-dir = %q, want the flag value", got)
	}
}

// newTestContext returns a CmdContext backed by a temp config file and a
// file-only secrets store, so tests never touch the real keyring or config.
func newTestContext(t *testing.T, cfg *config.Config) *CmdContext {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SKINT_BIN", t.TempDir())
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	mgr, err := config.NewManagerWithPath(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		cfg = config.NewDefaultConfig()
	}
	mgr.Set(cfg)
	if err := mgr.Save(); err != nil {
		t.Fatal(err)
	}
	sm, err := secrets.NewManager(true)
	if err != nil {
		t.Fatal(err)
	}
	return &CmdContext{ConfigMgr: mgr, Cfg: cfg, SecretsMgr: sm, OutputFormat: cfg.OutputFormat}
}

func TestResolveProviderLoadsKeyForCustomProvider(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Providers = []*config.Provider{{
		Name:      "myproxy",
		Type:      config.ProviderTypeCustom,
		BaseURL:   "https://proxy.example.com",
		APIType:   config.APITypeAnthropic,
		APIKeyRef: "file:myproxy",
	}}
	cc := newTestContext(t, cfg)
	if _, err := cc.SecretsMgr.StoreWithReference("myproxy", "sk-custom-123"); err != nil {
		t.Fatal(err)
	}

	p, err := cc.ResolveProvider("myproxy")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.GetAPIKey(); got != "sk-custom-123" {
		t.Errorf("custom provider key = %q, want the stored key", got)
	}
}

func TestResolveProviderErrorsOnMissingReferencedKey(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Providers = []*config.Provider{{
		Name:      "myproxy",
		Type:      config.ProviderTypeCustom,
		BaseURL:   "https://proxy.example.com",
		APIKeyRef: "file:myproxy",
	}}
	cc := newTestContext(t, cfg)
	if _, err := cc.ResolveProvider("myproxy"); err == nil {
		t.Error("want an error when api_key_ref cannot be resolved")
	}
}
