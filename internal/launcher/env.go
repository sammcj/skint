package launcher

import (
	"maps"
	"slices"
	"strings"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/providers"
)

// ProviderMarkerVar records which provider's variables skint exported, so a
// native launch can tell skint's values from the user's own Anthropic setup.
const ProviderMarkerVar = "SKINT_PROVIDER"

// ProviderEnvVars are the variables skint may export for a provider, plus the
// deprecated ANTHROPIC_SMALL_FAST_MODEL older versions exported and the marker.
var ProviderEnvVars = append(providers.ManagedEnvVars(), "ANTHROPIC_SMALL_FAST_MODEL", ProviderMarkerVar)

// routingOverrideVars change where Claude Code sends requests or which model
// it asks for, and outrank ANTHROPIC_BASE_URL / ANTHROPIC_AUTH_TOKEN. They're
// left alone for native launches, where the user's own setup should apply.
var routingOverrideVars = []string{
	"CLAUDE_CODE_USE_BEDROCK",
	"CLAUDE_CODE_USE_VERTEX",
	"CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_ANTHROPIC_AWS",
	"CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
	"CLAUDE_CODE_USE_MANTLE",
	"ANTHROPIC_CUSTOM_HEADERS",
	"ANTHROPIC_DEFAULT_MODEL",
	"ANTHROPIC_CUSTOM_MODEL_OPTION",
}

// ConflictingEnvVars are removed before applying a provider's variables.
var ConflictingEnvVars = slices.Concat(ProviderEnvVars, routingOverrideVars)

// FilterEnvVars removes the named variables from an environment slice.
// Entries without '=' are preserved as-is.
func FilterEnvVars(env []string, vars ...string) []string {
	varNames := make(map[string]bool, len(vars))
	for _, v := range vars {
		varNames[v] = true
	}

	var result []string
	for _, e := range env {
		name, _, ok := strings.Cut(e, "=")
		if !ok {
			result = append(result, e)
			continue
		}
		if !varNames[name] {
			result = append(result, e)
		}
	}

	return result
}

// ProviderVars returns the provider's variables plus the marker naming it.
func ProviderVars(p providers.Provider) map[string]string {
	vars := p.GetEnvVars()
	vars[ProviderMarkerVar] = p.Name()
	return vars
}

// EnvExtras returns the env keys every configured provider adds. They're
// cleared along with ProviderEnvVars when switching away from a provider.
func EnvExtras(cfg *config.Config) []string {
	var keys []string
	for _, p := range cfg.Providers {
		keys = append(keys, slices.Collect(maps.Keys(p.Env))...)
	}
	return keys
}

// exportedBySkint reports whether base carries the marker, i.e. skint set the
// provider variables in it (`eval "$(skint env)"`, or a nested launch).
func exportedBySkint(base []string) bool {
	return slices.ContainsFunc(base, func(e string) bool { return strings.HasPrefix(e, ProviderMarkerVar+"=") })
}

// NativeEnviron returns base for a native launch. Provider variables and
// extras are stripped only when the marker shows skint exported them;
// otherwise they are the user's own setup.
func NativeEnviron(base, extras []string) []string {
	if !exportedBySkint(base) {
		return base
	}
	return FilterEnvVars(base, slices.Concat(ProviderEnvVars, extras)...)
}

// ProviderEnviron returns base with conflicting variables removed and the
// provider's variables added. Other providers' extras are removed when skint
// exported them. Variables with empty values are omitted rather than exported
// empty: Claude Code's handling of an empty credential isn't documented, and
// unset is unambiguous.
func ProviderEnviron(base []string, provider providers.Provider, extras []string) []string {
	strip := ConflictingEnvVars
	if exportedBySkint(base) {
		strip = slices.Concat(strip, extras)
	}
	env := FilterEnvVars(base, strip...)
	vars := ProviderVars(provider)
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	// Extras may name a variable the user already has; the provider's wins.
	env = FilterEnvVars(env, keys...)
	for _, k := range keys {
		if vars[k] != "" {
			env = append(env, k+"="+vars[k])
		}
	}
	return env
}
