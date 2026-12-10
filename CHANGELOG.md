# Changelog

<!-- Add changes following the format below - keep them concise and leave this comment as-is, use date +'%F %H:%M' for the date and local time  -->

## 2026-12-10 09:13

### Added

- **Model tiers**: per-provider `model_mappings` for `opus`, `sonnet`, `haiku`, `fable` and `subagent` (Claude Code's `ANTHROPIC_DEFAULT_*_MODEL` and `CLAUDE_CODE_SUBAGENT_MODEL`), applied to every provider type. Unmapped tiers other than `subagent` fall back to the provider's main model on any provider with an endpoint, so one configured model covers them. `subagent` stays unset unless mapped, so each subagent uses its own model
- **Model names**: per-provider `model_names` set the `/model` picker labels (`ANTHROPIC_DEFAULT_*_MODEL_NAME`)
- **Provider env**: per-provider `env` map for extra Claude Code variables such as `CLAUDE_CODE_EFFORT_LEVEL`
- **Config upgrade**: schema 1.1. Older configs are migrated on load, backed up to `config.yaml.v<old>.bak`, and a notice lists the changes and new options. Untouched registry defaults and labels are refreshed, `model_mappings.small` becomes `haiku`, unknown `model_mappings` keys are dropped, and OpenAI-type providers are flagged. A read-only config dir upgrades in memory with a one-line warning
- **TUI**: model tier editor (`m` on a configured provider), and tier model fields on each provider form under the renamed "Main model" field. Model fields pick from the provider's fetched models, falling back to typed IDs when the list can't be fetched. The picker opens unfiltered on the current model, shows its typed filter, and lists exact-name suggestions (`opus`, `claude-opus`, `claude-opus-latest`, `global-claude-opus-latest` and the same per tier) first. The picker opens with Enter on a model field, so the arrow keys always move between fields. A tier can be left unset (`-` or the picker's "Not set" entry, saved as `""`) so Claude Code uses its own default. The Anthropic API provider shows no tier fields, as Claude Code's own models apply. Pasted text goes into the focused field or picker filter. The selected provider in the list is highlighted with a background colour. Forms taller than the terminal scroll to keep the focused field (and its picker) in view, with the key help and any error pinned at the bottom. Saving (Enter on other fields, or Ctrl+S) asks for confirmation (`y`). `skint config <provider>` opens that provider's screen directly
- **Launch**: warns when a Claude Code `settings.json` `env` block sets a variable skint controls, since it overrides skint's value
- `skint uninstall --dry-run`; release `SHA256SUMS`, checked by `install.sh`

### Changed

- **Providers**: one implementation for all types. Registry defaults refreshed: Z.AI `glm-5.4[1m]`, MiniMax `MiniMax-M4[1m]`, Kimi Code `https://api.kimi.ai/coding/` with `k3.1-pro` and `ANTHROPIC_API_KEY` (existing `api.kimi.com` China-endpoint configs are kept, with a note), Moonshot `kimi-k3[1m]`, DeepSeek `deepseek-flash[1m]`, llama.cpp port `9931` (new configs only; existing local `base_url`s are kept and the upgrade notes the new port)
- **Removed**: NVIDIA NIM and OpenAI-compatible custom providers. Claude Code ignores `OPENAI_*`, so these silently ran on the Claude subscription. `ANTHROPIC_SMALL_FAST_MODEL` (deprecated) is no longer set
- Custom providers no longer require an API key. Keyless third-party endpoints get a placeholder token so Claude Code never sends the claude.ai OAuth token to them
- Default bin dir is `~/.local/bin` on all platforms; `--bin-dir` is honoured
- Empty `default_provider` means native for `skint exec`, matching `skint env`
- **Dependencies**: Go 1.27.5; TUI moved to Bubble Tea v2 (`charm.land/bubbletea/v2`), Lip Gloss v2 and Bubbles v2; other modules updated

### Fixed

- Launch strips `CLAUDE_CODE_USE_BEDROCK`/`VERTEX`/`FOUNDRY` and other routing overrides; `skint env` unsets the previous provider's variables. Exports now carry a `SKINT_PROVIDER` marker, and native launches (TUI, `use native`, `exec`) strip skint-exported variables only when it is present
- `uninstall` with `--config` deleted the config file's whole parent directory; it now removes only skint paths, deletes stored keys, and reports errors. The interactive confirmation phrase can now match
- `--output`, `--no-color` and `--no-banner` were written into `config.yaml`; `output_format` from the config was ignored
- `skint --continue use <provider>`, `--config` before `use`/`exec`, and `use --help` now work; `use` applies `claude_args`
- `config remove` of the default provider failed after deleting its key
- `skint test` exits non-zero on failure; errors print once without usage text
- TUI: editing a custom provider wiped its saved key; re-entering a key dropped hand edits; duplicate list entries; Tab stuck in the model picker; spaces dropped; mouse capture blocked text selection; model fetch ignored local auth tokens and saved keys
- Generated `skint-<name>` scripts are re-tightened to `0700` when overwritten and no longer source the retired `secrets.env`
- `install.sh` downloaded asset names CI never published and its source fallback was unreachable; release workflow no longer expands commit messages into shell
- Legacy bash migration unescaped `\\n` incorrectly
- Provider `env` extras leaked into native and other-provider launches; they're now stripped when `SKINT_PROVIDER` is present. `env` keys must be valid shell names
- `generate-scripts` no longer writes a `skint-native` that cleared the user's own Anthropic or Bedrock setup
- TUI: renaming a custom provider left its key stored under the old name; the key moves to the new name and the old secret is deleted only after the config saves. `skint config <provider>` now honours the launch and test actions
- `install.sh` uses the `/releases/latest/download` redirect (no API rate limit) and leaves the Go version check to `go build`

## 2026-10-07 06:15

### Fixed

- **Config**: `SKINT_FORCE_FILE_STORE` is no longer written to `config.yaml` on save, matching the other `SKINT_*` overrides
- **Secrets**: `file:` key references now resolve when the OS keyring is in use (previously `file store not initialized`), so keys saved inside a sandbox with `SKINT_FORCE_FILE_STORE` keep working outside it

## 2026-07-06 17:05

### Fixed

- **Model selection**: builtin and local providers now export `ANTHROPIC_MODEL` from the user-selected `Model` field (previously only `DefaultModel` was used, so the `anthropic` builtin and local providers silently dropped the chosen model). `EffectiveModel()` now prefers `Model` over `DefaultModel`, and `FromConfig` applies this uniformly
- **TUI**: async model-fetch results no longer hijack keystrokes. Fetches are tagged with a generation counter; stale results (fetch superseded, picker reset, or focus moved off the model field) are discarded, so a late fetch can no longer open the picker while the user types their API key
- **TUI**: entering the custom provider flow now clears any stale `selectedProvider`, so the success screen launches the provider just configured rather than a previously selected one
- `skint use <provider> --flag` no longer errors with "unknown flag"; the command now passes flags through to claude (`DisableFlagParsing`), matching `skint exec`
- **Security**: generated provider scripts are written `0700` (owner-only) instead of `0755`, as they embed plaintext API keys; `generate-scripts` now warns that keys are embedded
- **Critical**: removed `generateMainScript`, which wrote a `skint` bash wrapper into the bin dir that could overwrite the installed Go binary and exec itself in an infinite loop
- **Config**: `SKINT_*` / `NO_COLOR` environment overrides are no longer written to `config.yaml` on save (reverted to persisted values before marshalling); deliberate runtime changes (e.g. selecting a new default provider in the TUI) still persist even when the same field is env-overridden
- **Config**: `SKINT_DEFAULT_PROVIDER` naming an unknown provider is now non-fatal, warns to stderr and falls back to the persisted default instead of breaking every command
- **Config**: `Save()` is now atomic (temp file + `fsync` + rename), so a crash mid-write can't destroy the config

### Added

- TUI test suite (`internal/tui/tui_test.go`) covering the fetch-generation and stale-selection fixes

## 2026-04-26 20:27

### Added

- `force_file_store` config option and `SKINT_FORCE_FILE_STORE` env var (`1`/`0`, `true`/`false`; invalid values are ignored with a warning) to bypass OS keyring and use the AES-256-GCM encrypted file store -- useful for sandboxed environments where keyring access is undesirable
- With `force_file_store` enabled, `keyring:` key references return an error asking you to re-enter the key instead of calling the OS keyring
- `SKINT_*` env overrides (including `SKINT_FORCE_FILE_STORE`) now apply when `config.yaml` does not exist

## 2026-03-04 12:00

### Fixed
- `skint use` now passes `--resume` and `--continue` flags through to claude (previously only the TUI path did)
- README incorrectly listed `-c` as shorthand for both `--config` and `--continue`; `--config` has no shorthand
- Reset `ClaudeExtraArgs` before appending to prevent potential accumulation

## 2026-03-03 22:07

### Added
- `--resume <session-id>` and `--continue` / `-c` flags to pass through to claude for session resumption
## 2026-03-26

### Fixed

- **Security**: Shell injection in `env` command via unescaped single quotes in export values
- **Security**: `config.Save()` now checks for symlinks before writing (matching `Load()` behaviour)
- **Security**: `GenerateScript` now properly shell-escapes display names and env var values
- **Critical**: `ScreenOpenRouter` TUI dead-end state - pressing 'o' now correctly navigates to OpenRouter config
- Selecting "native" provider in TUI caused validation error on save because `Validate()` required it to be in the providers list
- Non-deterministic `unescape()` in migration due to map iteration order - now uses ordered slice
- OpenRouter `FromConfig` unconditionally blanking model when only `DefaultModel` was set
- `BuiltinProvider.GetEnvVars` now clears the conflicting API key env var (AUTH_TOKEN vs API_KEY)
- `LocalProvider.GetEnvVars` now always clears API key vars to prevent env leakage via `skint env`
- All `ui/` output functions (`Success`, `Info`, `Log`, `Dim`), `components.go`, and `menu.go` now write to stderr, preventing contamination of `eval "$(skint env)"` stdout
- `ErrorWithContext` no longer mixes stdout and stderr
- `Box` right-border ANSI misalignment when colours are enabled
- `exec` command now propagates the child process exit code instead of always exiting 1
- Legacy plaintext `APIKey` field cleared from config on load when `APIKeyRef` exists
- `fetchOpenRouter` now respects the `baseURL` parameter instead of always hitting the public endpoint

### Removed

- Dead `ScreenOpenRouter` and `ScreenConfirm` TUI screen constants
- Non-existent "China" provider category reference in `ui/menu.go`

### Added

- `env` command now respects `--output json` and `--output plain` flags (shell comment header only emitted in default shell mode)

## 2026-02-16 18:00

### Improved

- Deduplicated env var filtering logic: extracted shared `FilterEnvVars()` and `ConflictingEnvVars` into `internal/launcher/env.go`, removed duplicate in `commands/exec.go`
- Replaced `go-homedir` dependency with stdlib `os.UserHomeDir()` (available since Go 1.12)
- Made provider `NewRegistry()` a `sync.Once` singleton to avoid redundant re-registration
- Replaced `sort.Slice` with `slices.SortFunc` + `cmp.Compare` in model sorting
- Initialised `ui.Colors` and `ui.Sym` with safe defaults at declaration to prevent nil-pointer panics if `Init()` hasn't run

### Fixed

- `ui.Success()` used builtin `println()` (writes to stderr) instead of `fmt.Println()` (stdout)

### Added

- Tests for `ui.MaskKey()` (`internal/ui/components_test.go`)
- Tests for config `Manager`: Load, Save, round-trip, env overrides, XDG paths (`internal/config/manager_test.go`)
- Tests for config migration: `unescape`, `LoadSecrets`, `HasOldInstallation`, `Import`, `Cleanup` (`internal/config/migrate_test.go`)
