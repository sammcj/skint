package commands

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sammcj/skint/internal/config"
	"github.com/spf13/cobra"
)

// TestPassthroughParsing checks that skint flags before a subcommand are
// parsed while everything after use's provider / exec's command passes through.
func TestPassthroughParsing(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantArgs  []string
		wantExtra []string
		wantCfg   string
	}{
		{"global flag before use", []string{"--continue", "use", "ollama"}, []string{"ollama"}, []string{"--continue"}, ""},
		{"claude flags after provider", []string{"use", "zai", "--model", "x", "-c"}, []string{"zai", "--model", "x", "-c"}, nil, ""},
		{"config flag honoured", []string{"--config", "/tmp/x.yaml", "use", "zai"}, []string{"zai"}, nil, "/tmp/x.yaml"},
		{"exec passes command flags", []string{"exec", "env", "-i", "--foo"}, []string{"env", "-i", "--foo"}, nil, ""},
		{"global flag after exec, before command", []string{"exec", "--resume", "abc", "env"}, []string{"env"}, []string{"--resume", "abc"}, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := NewRootCmd("test")
			var cc *CmdContext
			// Read the parsed flags but skip initialize, which touches disk.
			root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
				cc = &CmdContext{}
				resume, _ := cmd.Flags().GetString("resume")
				cont, _ := cmd.Flags().GetBool("continue")
				if resume != "" {
					cc.ClaudeExtraArgs = append(cc.ClaudeExtraArgs, "--resume", resume)
				}
				if cont {
					cc.ClaudeExtraArgs = append(cc.ClaudeExtraArgs, "--continue")
				}
				cc.cfgFile, _ = cmd.Flags().GetString("config")
				return nil
			}
			var gotArgs []string
			capture := func(cmd *cobra.Command, args []string) error { gotArgs = args; return nil }
			use, exec := NewUseCmd(), NewExecCmd()
			use.RunE, exec.RunE = capture, capture
			root.AddCommand(use, exec)
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(gotArgs, tc.wantArgs) {
				t.Errorf("args = %v, want %v", gotArgs, tc.wantArgs)
			}
			if !slices.Equal(cc.ClaudeExtraArgs, tc.wantExtra) {
				t.Errorf("extra = %v, want %v", cc.ClaudeExtraArgs, tc.wantExtra)
			}
			if cc.cfgFile != tc.wantCfg {
				t.Errorf("config = %q, want %q", cc.cfgFile, tc.wantCfg)
			}
		})
	}
}

func TestUseHelpWorks(t *testing.T) {
	root := NewRootCmd("test")
	use := NewUseCmd()
	called := false
	use.RunE = func(*cobra.Command, []string) error { called = true; return nil }
	root.AddCommand(use)
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetArgs([]string{"use", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if called || !strings.Contains(buf.String(), "Launch Claude Code using the specified provider") {
		t.Errorf("use --help should print help, called=%v output=%q", called, buf.String())
	}
}

// setupCLIEnv isolates a full root-command run from the real home directory.
func setupCLIEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "SKINT_BIN"} {
		t.Setenv(k, t.TempDir())
	}
	t.Setenv("SKINT_FORCE_FILE_STORE", "1")
	for _, k := range []string{"SKINT_OUTPUT_FORMAT", "SKINT_NO_BANNER", "SKINT_NO_COLOR", "NO_COLOR", "SKINT_DEFAULT_PROVIDER"} {
		t.Setenv(k, "")
	}
}

func newFullRoot() *RootCmd {
	root := NewRootCmd("test")
	root.AddCommand(NewConfigCmd(), NewListCmd())
	return root
}

func TestGenerateScriptsSkipsNative(t *testing.T) {
	setupCLIEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "c.yaml")
	yaml := "version: \"" + config.ConfigVersion + "\"\nproviders:\n  - {name: native, type: builtin, display_name: Claude Subscription}\n  - {name: ollama, type: local, base_url: http://localhost:11434, model: m}\n"
	if err := os.WriteFile(cfgPath, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	root := NewRootCmd("test")
	root.AddCommand(NewGenerateCmd())
	root.SetArgs([]string{"--config", cfgPath, "--no-input", "generate-scripts"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	bin := os.Getenv("SKINT_BIN")
	if _, err := os.Stat(filepath.Join(bin, "skint-ollama")); err != nil {
		t.Errorf("skint-ollama not generated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bin, "skint-native")); err == nil {
		t.Error("skint-native generated; it would clear the user's own Anthropic setup")
	}
}

func TestInvalidOutputFlagErrors(t *testing.T) {
	setupCLIEnv(t)
	root := newFullRoot()
	root.SetArgs([]string{"--output", "xml", "list"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "--output") {
		t.Fatalf("want an --output error, got %v", err)
	}
}

func TestFlagsAreNotPersistedAndRemovingDefaultClearsIt(t *testing.T) {
	setupCLIEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "c.yaml")
	yaml := `version: "1.1"
default_provider: ollama
output_format: human
color_enabled: true
no_banner: false
providers:
  - name: ollama
    type: local
    base_url: http://localhost:11434
  - name: lmstudio
    type: local
    base_url: http://localhost:1234
`
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	root := newFullRoot()
	root.SetArgs([]string{"--config", cfgPath, "--output", "json", "--no-banner", "--no-color", "-y", "config", "remove", "ollama"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config remove: %v", err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	saved := string(data)
	for _, want := range []string{"output_format: human", "no_banner: false", "color_enabled: true", `default_provider: ""`} {
		if !strings.Contains(saved, want) {
			t.Errorf("saved config missing %q:\n%s", want, saved)
		}
	}
	if strings.Contains(saved, "name: ollama") {
		t.Errorf("ollama should be removed:\n%s", saved)
	}
}

func TestOutputFormatFromConfigApplies(t *testing.T) {
	setupCLIEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "c.yaml")
	yaml := "version: \"1.1\"\noutput_format: json\nproviders:\n  - name: ollama\n    type: local\n    base_url: http://localhost:11434\n"
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	root := newFullRoot()
	root.SetArgs([]string{"--config", cfgPath, "list"})
	var err error
	out := captureStdout(t, func() { err = root.Execute() })
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if json.Unmarshal([]byte(out), &got) != nil {
		t.Errorf("output_format: json in config should give JSON output, got %q", out)
	}
}

func TestRemoveProviderKeepsKeyWhenSaveFails(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Providers = []*config.Provider{{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic", APIKeyRef: "file:zai"}}
	cc := newTestContext(t, cfg)
	if _, err := cc.SecretsMgr.StoreWithReference("zai", "sk-zai"); err != nil {
		t.Fatal(err)
	}
	// Save refuses to write through a symlink.
	path := cc.ConfigMgr.ConfigFile()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "elsewhere"), path); err != nil {
		t.Fatal(err)
	}

	if err := removeProvider(cc, "zai"); err == nil {
		t.Fatal("want save error")
	}
	if _, err := cc.SecretsMgr.Retrieve("zai"); err != nil {
		t.Error("key must survive a failed save")
	}
}

func TestRemoveProviderDeletesKeyAfterSave(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Providers = []*config.Provider{{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic", APIKeyRef: "file:zai"}}
	cfg.DefaultProvider = "zai"
	cc := newTestContext(t, cfg)
	if _, err := cc.SecretsMgr.StoreWithReference("zai", "sk-zai"); err != nil {
		t.Fatal(err)
	}
	if err := removeProvider(cc, "zai"); err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultProvider != "" {
		t.Errorf("default provider = %q, want cleared", cfg.DefaultProvider)
	}
	if _, err := cc.SecretsMgr.Retrieve("zai"); err == nil {
		t.Error("key should be deleted")
	}
}

func TestExecEnvironNativeWhenNoDefault(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Providers = []*config.Provider{{Name: "ollama", Type: config.ProviderTypeLocal, BaseURL: "http://localhost:11434"}}
	cc := newTestContext(t, cfg)
	base := []string{"ANTHROPIC_BASE_URL=http://stale", "ANTHROPIC_AUTH_TOKEN=stale", "PATH=/bin", "SKINT_PROVIDER=zai"}

	env, label, err := execEnviron(cc, base)
	if err != nil {
		t.Fatal(err)
	}
	if label != "native Anthropic" || !slices.Equal(env, []string{"PATH=/bin"}) {
		t.Errorf("empty default should be native with skint-exported vars stripped, got %q %v", label, env)
	}

	// Without the marker the variables are the user's own and must survive.
	own := base[:3]
	if env, _, _ = execEnviron(cc, own); !slices.Equal(env, own) {
		t.Errorf("native exec changed the user's own env: %v", env)
	}

	cfg.DefaultProvider = "ollama"
	env, _, err = execEnviron(cc, base)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(env, "ANTHROPIC_BASE_URL=http://localhost:11434") || slices.Contains(env, "ANTHROPIC_BASE_URL=http://stale") {
		t.Errorf("default provider env not applied: %v", env)
	}
}

func TestTestCommandExitStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + ln.Addr().String()
	_ = ln.Close()

	tests := []struct {
		name     string
		provider *config.Provider
		wantErr  bool
	}{
		{"reachable", &config.Provider{Name: "up", Type: config.ProviderTypeLocal, BaseURL: srv.URL}, false},
		{"unreachable", &config.Provider{Name: "down", Type: config.ProviderTypeLocal, BaseURL: closedURL}, true},
		{"missing key", &config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: srv.URL}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.NewDefaultConfig()
			cfg.OutputFormat = config.FormatPlain
			cfg.Providers = []*config.Provider{tc.provider}
			cc := &CmdContext{Cfg: cfg}
			var err error
			captureStdout(t, func() { err = runSub(t, cc, NewTestCmd()) })
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
