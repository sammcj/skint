package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/providers"
)

func TestGenerateScriptPermissions(t *testing.T) {
	dir := t.TempDir()
	p, err := providers.FromConfig(&config.Provider{
		Name:    "zai",
		Type:    config.ProviderTypeBuiltin,
		BaseURL: "https://api.z.ai/api/anthropic",
	})
	if err != nil {
		t.Fatalf("FromConfig: %v", err)
	}
	p.SetAPIKey("secret-key")

	if err := GenerateScript(p, dir); err != nil {
		t.Fatalf("GenerateScript: %v", err)
	}

	info, err := os.Stat(filepath.Join(dir, "skint-zai"))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0700 {
		t.Errorf("script permissions: got %o, want 0700 (embeds an API key)", perm)
	}
}

// envEqual reports whether two environment slices contain the same entries
// in the same order. Both nil and empty slices are treated as equivalent.
func envEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("length mismatch: got %d, want %d\ngot:  %v\nwant: %v", len(got), len(want), got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("mismatch at index %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFilterEnvVars(t *testing.T) {
	tests := []struct {
		name string
		env  []string
		vars []string
		want []string
	}{
		{
			name: "matching vars are removed",
			env:  []string{"FOO=bar", "BAZ=qux", "KEEP=yes"},
			vars: []string{"FOO", "BAZ"},
			want: []string{"KEEP=yes"},
		},
		{
			name: "non-matching vars are preserved",
			env:  []string{"ALPHA=1", "BRAVO=2", "CHARLIE=3"},
			vars: []string{"DELTA", "ECHO"},
			want: []string{"ALPHA=1", "BRAVO=2", "CHARLIE=3"},
		},
		{
			name: "entries without equals sign are preserved",
			env:  []string{"NOEQUALS", "HAS=value", "ANOTHER"},
			vars: []string{"HAS"},
			want: []string{"NOEQUALS", "ANOTHER"},
		},
		{
			name: "empty env returns nil",
			env:  []string{},
			vars: []string{"ANYTHING"},
			want: nil,
		},
		{
			name: "nil env returns nil",
			env:  nil,
			vars: []string{"ANYTHING"},
			want: nil,
		},
		{
			name: "multiple vars removed at once",
			env: []string{
				"ANTHROPIC_BASE_URL=https://example.com",
				"ANTHROPIC_API_KEY=sk-secret",
				"HOME=/home/user",
				"OPENAI_API_KEY=oai-secret",
				"PATH=/usr/bin",
			},
			vars: []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_API_KEY", "OPENAI_API_KEY"},
			want: []string{"HOME=/home/user", "PATH=/usr/bin"},
		},
		{
			name: "duplicate entries with same key are all removed",
			env:  []string{"DUP=first", "KEEP=yes", "DUP=second", "DUP=third"},
			vars: []string{"DUP"},
			want: []string{"KEEP=yes"},
		},
		{
			name: "no vars to remove preserves everything",
			env:  []string{"A=1", "B=2"},
			vars: []string{},
			want: []string{"A=1", "B=2"},
		},
		{
			name: "value containing equals sign is handled correctly",
			env:  []string{"CONN=host=localhost;port=5432", "DROP=me"},
			vars: []string{"DROP"},
			want: []string{"CONN=host=localhost;port=5432"},
		},
		{
			name: "key name is a substring of another key",
			env:  []string{"FOO=1", "FOOBAR=2", "FOO_BAR=3"},
			vars: []string{"FOO"},
			want: []string{"FOOBAR=2", "FOO_BAR=3"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Take a copy so we can verify the original slice is not mutated.
			var orig []string
			if tc.env != nil {
				orig = slices.Clone(tc.env)
			}

			got := FilterEnvVars(tc.env, tc.vars...)

			envEqual(t, got, tc.want)

			// Verify the input slice was not mutated.
			if orig != nil {
				envEqual(t, tc.env, orig)
			}
		})
	}
}

func zaiProvider(t *testing.T) providers.Provider {
	t.Helper()
	p, err := providers.FromConfig(&config.Provider{
		Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic", DefaultModel: "glm",
		Env: map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "max"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.SetAPIKey("zai-key")
	return p
}

func TestProviderEnviron(t *testing.T) {
	base := []string{
		"PATH=/bin",
		"CLAUDE_CODE_USE_BEDROCK=1",          // would outrank the provider's token
		"ANTHROPIC_DEFAULT_OPUS_MODEL=stale", // left by an earlier eval
		"ANTHROPIC_SMALL_FAST_MODEL=stale",   // deprecated, exported by old versions
		"ANTHROPIC_API_KEY=sk-real",          // must not reach a third party
		"CLAUDE_CODE_EFFORT_LEVEL=low",       // provider env extra wins
	}

	env := ProviderEnviron(base, zaiProvider(t), nil)

	for _, want := range []string{"PATH=/bin", "ANTHROPIC_BASE_URL=https://api.z.ai/api/anthropic", "ANTHROPIC_AUTH_TOKEN=zai-key",
		"ANTHROPIC_DEFAULT_OPUS_MODEL=glm", "CLAUDE_CODE_EFFORT_LEVEL=max", "SKINT_PROVIDER=zai"} {
		if !slices.Contains(env, want) {
			t.Errorf("missing %s in %v", want, env)
		}
	}
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		switch name {
		case "CLAUDE_CODE_USE_BEDROCK", "ANTHROPIC_SMALL_FAST_MODEL", "ANTHROPIC_API_KEY":
			t.Errorf("%s should have been removed", e)
		}
	}
	if n := slices.IndexFunc(env, func(e string) bool { return strings.HasPrefix(e, "CLAUDE_CODE_EFFORT_LEVEL=") }); n < 0 ||
		slices.ContainsFunc(env[n+1:], func(e string) bool { return strings.HasPrefix(e, "CLAUDE_CODE_EFFORT_LEVEL=") }) {
		t.Errorf("CLAUDE_CODE_EFFORT_LEVEL should appear exactly once: %v", env)
	}
}

func TestProviderEnviron_StripsOtherProvidersExtras(t *testing.T) {
	extras := []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW"}
	own := []string{"PATH=/bin", "CLAUDE_CODE_AUTO_COMPACT_WINDOW=50000"}
	if env := ProviderEnviron(own, zaiProvider(t), extras); !slices.Contains(env, "CLAUDE_CODE_AUTO_COMPACT_WINDOW=50000") {
		t.Errorf("user's own variable removed without a skint marker: %v", env)
	}
	// Left by a previous provider's eval: the marker is present
	exported := append(slices.Clone(own), "SKINT_PROVIDER=other")
	if env := ProviderEnviron(exported, zaiProvider(t), extras); slices.Contains(env, "CLAUDE_CODE_AUTO_COMPACT_WINDOW=50000") {
		t.Errorf("previous provider's extra leaked into zai: %v", env)
	}
}

func TestProviderEnvVars_LeavesUserRoutingForNative(t *testing.T) {
	// Native launches strip skint's own variables but keep the user's choice
	// of Bedrock/Vertex/etc.
	if slices.Contains(ProviderEnvVars, "CLAUDE_CODE_USE_BEDROCK") {
		t.Error("ProviderEnvVars must not include CLAUDE_CODE_USE_BEDROCK")
	}
	for _, v := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_DEFAULT_FABLE_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL", "ANTHROPIC_SMALL_FAST_MODEL"} {
		if !slices.Contains(ProviderEnvVars, v) {
			t.Errorf("ProviderEnvVars missing %s", v)
		}
	}
	if !slices.Contains(ConflictingEnvVars, "CLAUDE_CODE_USE_BEDROCK") {
		t.Error("ConflictingEnvVars must include CLAUDE_CODE_USE_BEDROCK")
	}
}

func TestGenerateScript_TightensExistingFileAndContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "skint-zai")
	if err := os.WriteFile(path, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := GenerateScript(zaiProvider(t), dir); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0700 {
		t.Errorf("perm = %o, want 0700", perm)
	}
	data, _ := os.ReadFile(path)
	script := string(data)
	for _, want := range []string{"export ANTHROPIC_AUTH_TOKEN='zai-key'", "unset ANTHROPIC_API_KEY", "unset CLAUDE_CODE_USE_BEDROCK", "exec claude \"$@\""} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "secrets.env") {
		t.Error("script still sources the retired secrets.env")
	}
}

func TestShellExports_QuotesValues(t *testing.T) {
	out := ShellExports(map[string]string{"ANTHROPIC_MODEL": "it's", "ANTHROPIC_API_KEY": ""}, "EXTRA_VAR")
	if !strings.Contains(out, "export ANTHROPIC_MODEL='it'\"'\"'s'") {
		t.Errorf("value not quoted safely:\n%s", out)
	}
	if !strings.Contains(out, "unset ANTHROPIC_API_KEY\n") || !strings.Contains(out, "unset EXTRA_VAR\n") {
		t.Errorf("missing unset lines:\n%s", out)
	}
	if strings.Contains(out, "unset ANTHROPIC_MODEL") {
		t.Errorf("exported var also unset:\n%s", out)
	}
}

func TestSettingsEnvConflicts(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "settings.json")
	broken := filepath.Join(dir, "broken.json")
	_ = os.WriteFile(user, []byte(`{"env":{"ANTHROPIC_BASE_URL":"https://elsewhere","OTHER":"1"}}`), 0600)
	_ = os.WriteFile(broken, []byte("{not json"), 0600)

	got := SettingsEnvConflicts([]string{user, broken, filepath.Join(dir, "missing.json")}, ConflictingEnvVars)

	if len(got) != 1 || got[0].File != user || got[0].Var != "ANTHROPIC_BASE_URL" {
		t.Errorf("conflicts = %+v", got)
	}
}

func TestNativeEnviron(t *testing.T) {
	own := []string{"PATH=/bin", "ANTHROPIC_API_KEY=sk-own", "ANTHROPIC_BASE_URL=https://corp-gw", "CLAUDE_CODE_USE_BEDROCK=1"}
	extras := []string{"ANTHROPIC_CUSTOM_HEADERS_EXTRA"}
	own = append(own, "ANTHROPIC_CUSTOM_HEADERS_EXTRA=mine")
	if got := NativeEnviron(own, extras); !slices.Equal(got, own) {
		t.Errorf("user's own setup changed without a skint marker: %v", got)
	}

	exported := append(slices.Clone(own), "SKINT_PROVIDER=zai", "ANTHROPIC_DEFAULT_OPUS_MODEL=glm")
	got := NativeEnviron(exported, extras)
	for _, e := range got {
		name, _, _ := strings.Cut(e, "=")
		if slices.Contains(ProviderEnvVars, name) || slices.Contains(extras, name) {
			t.Errorf("%s left in a native env after skint exported provider vars", e)
		}
	}
	if !slices.Contains(got, "CLAUDE_CODE_USE_BEDROCK=1") || !slices.Contains(got, "PATH=/bin") {
		t.Errorf("unrelated vars removed: %v", got)
	}
}
