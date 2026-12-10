# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Development

```bash
make build          # Build binary (version from git tag, ldflags injection)
make test           # Run all tests: go test -v ./...
make lint           # golangci-lint plus a gofmt check
make fmt            # Format code
make install        # Build and install to ~/.local/bin
make deps           # Download and tidy modules
make release        # Cross-compile release binaries and SHA256SUMS to dist/
```

Run a single test: `go test -v -run TestName ./internal/package/...`

<ARCHITECTURE>
Skint is a CLI launcher that wraps Claude Code with different LLM provider configurations. It sets environment variables (ANTHROPIC_BASE_URL, ANTHROPIC_AUTH_TOKEN, model tiers, etc.) then exec's into the `claude` binary.

**Package dependency flow:**
`main.go` (repo root) -> `internal/commands` -> `internal/{config,providers,launcher,models,secrets,tui,ui}`

**Key packages:**
- `commands/` - Cobra command definitions. Per-run state (`ConfigMgr`, `SecretsMgr`, `Cfg`, global flags) lives in `CmdContext` (`context.go`), built by `initialize` in `root.go` via `PersistentPreRunE`. All subcommands register in `main.go`. `upgrade_notice.go` prints the config upgrade notice.
- `config/` - YAML config (XDG: `~/.config/skint/config.yaml`). `schema.go` defines `Config`, `Provider` and `ModelTiers`. `config.go` has the `Manager`, whose `Load` runs `upgrade.go` on older configs (backup, save, `Manager.Upgrade()` result for the notice). `migrate.go` imports from the old bash version.
- `providers/` - One `provider` implementation for every type; types differ only in config. `FromConfig` builds one from a `config.Provider` and refuses `api_type: openai`. The registry of built-ins is data in `provider.go`; `Definition.ToConfig()` clones an entry into a `config.Provider`.
- `models/` - Model list fetching for the TUI picker: OpenAI-style `/v1/models`, Ollama `/api/tags`, OpenRouter public listing.
- `launcher/` - `ProviderEnviron` builds the child env (strips `ConflictingEnvVars`, adds the provider's vars). `ShellExports` backs `skint env` and generated scripts. Warns when a Claude Code settings.json `env` block sets a var skint controls. `syscall.Exec` on Unix, `exec.Command` on Windows.
- `secrets/` - OS keyring with AES-256-GCM encrypted file fallback (`~/.local/share/skint/secrets.enc`). Key refs are `keyring:<name>` or `file:<name>`. `force_file_store` (`SKINT_FORCE_FILE_STORE`) skips the keyring for sandboxed use; no `keyring.*` call may be reachable in that mode, so `keyring:` refs return an error instead of falling back.
- `tui/` - Bubble Tea UI. `model.go` is the state machine, `modelpicker.go` the async model picker.
- `ui/` - Non-interactive CLI output helpers (colours, prompts, spinner).

**Provider -> env vars** (`provider.GetEnvVars()`), the core logic:
- `ANTHROPIC_BASE_URL` when set; OpenRouter defaults to `https://openrouter.ai/api`. `native` and `anthropic` have none.
- Key goes in `ANTHROPIC_AUTH_TOKEN`, or `ANTHROPIC_API_KEY` when `KeyEnvVar` says so (`anthropic`, `kimi`); the other one is emptied. A provider with a base URL but no key gets `PlaceholderToken` so Claude Code never sends the user's claude.ai OAuth token to a third party.
- `ANTHROPIC_MODEL` from `EffectiveModel()`; tiers from `model_mappings` via `TierEnvVars`. Unmapped tiers other than `subagent` fall back to the main model for every provider with a base URL (OpenRouter's is implicit). A tier mapped to `""` stays unset (the TUI shows it as `-`).
- `model_names` -> `ANTHROPIC_DEFAULT_*_MODEL_NAME`; `env` extras are applied last.
- Empty values mean "unset"; `ProviderEnviron` omits them rather than exporting empty.
</ARCHITECTURE>

<CONVENTIONS>
- Config version is `config.ConfigVersion` (string in YAML). Provider types are constants in `config/schema.go`: `builtin`, `openrouter`, `local`, `custom`. Custom `api_type` `openai` still loads (so upgrades can flag it) but can't launch.
- Output formats: `human`, `json`, `plain` - all commands should respect the `--output` global flag
- Environment variable overrides use `SKINT_` prefix (e.g. `SKINT_DEFAULT_PROVIDER`, `SKINT_VERBOSE`)
- Banner and notices go to stderr, not stdout
- Running with no subcommand launches the interactive TUI; pressing 'u', or choosing launch on the success screen, launches claude
- `config.ClaudeArgs` (YAML: `claude_args`) holds default arguments passed to claude on launch (e.g. `["--continue"]`)
- `config.Provider.IsConfigured()` checks `APIKeyRef` (persisted) rather than `resolvedAPIKey` (runtime-only) - always prefer this over checking `GetAPIKey()`. `NeedsAPIKey()` is false for local and custom providers.
- Provider categories in TUI: Native (`native`, `anthropic`), International, Local. No China category.
- Release platforms (linux-amd64, linux-arm64, darwin-arm64) are listed in `.github/workflows/build-and-release.yml`, the `Makefile` `build-all` target and `scripts/install.sh`; change all three together.
- After making anything other than minor changes update `CHANGELOG.md` with a concise bullet-point summary of changes made.
</CONVENTIONS>

<GOTCHAS>
- `syscall.Exec` replaces the process entirely - code after the exec call never runs
- `config.Provider` has both `APIKey` (for migration only, stored in YAML) and `resolvedAPIKey` (unexported, loaded at runtime from keyring/file) - always use `GetAPIKey()`/`SetResolvedAPIKey()`, never read `APIKey` directly
- New `SKINT_*` overrides that map to a `Config` field must be recorded in `envOverrides` (in `applyEnvOverrides`) and reverted in `configForSave`, otherwise `Save` writes the transient env value to `config.yaml`
- Changing a registry default (display name, description, base URL, default model, key var, model mappings) requires bumping `config.ConfigVersion` and adding the old -> new values to `config.DefaultsUpgrades`, or existing users keep the stale value. `TestDefaultsUpgrades_MatchRegistry` enforces that the `New` values match the registry.
- A new variable skint exports must be added to `providers.ManagedEnvVars` (or `launcher.ProviderEnvVars`), so native launches and `skint env --unset` clear it. Native launches strip them only when `SKINT_PROVIDER` (the export marker) is present; otherwise they are the user's own settings
- TUI tests drive `Model.Update` / handlers directly (no TTY); see `internal/tui/tui_test.go`. Tests press keys by name (`press(m, "ctrl+s")`) through `namedKeys` in `flows_test.go`
- Bubble Tea v2: match keys with `msg.String()` (`"enter"`, `"ctrl+s"`, `"shift+tab"`) and read typed text from `msg.Text`. Pasted text arrives as `tea.PasteMsg`, not key presses, and is routed by `Model.paste`
</GOTCHAS>
