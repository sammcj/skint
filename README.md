# Skint

Multi-provider launcher for [Claude Code](https://docs.anthropic.com/en/docs/claude-code). Switch between LLM providers with a single command: Z.AI, MiniMax, Kimi, Moonshot, DeepSeek, OpenRouter, the Anthropic API, local servers (Ollama, LM Studio, llama.cpp) and any other Anthropic Messages API endpoint, without reconfiguring Claude Code each time.

Skint sets the environment variables Claude Code reads (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, model tiers, etc.) and then exec's into the `claude` binary, replacing the current process for clean signal handling.

![](screenshots/screenshot-1.jpeg)
![](screenshots/screenshot-2.jpeg)

## Install

Install script (Linux amd64/arm64, macOS Apple Silicon). Downloads the release binary to `~/.local/bin` and checks it against the release's `SHA256SUMS`. On other platforms, or if the download fails, it builds from source (needs git and Go):

```bash
curl -fsSL https://raw.githubusercontent.com/sammcj/skint/main/scripts/install.sh -o install.sh
bash install.sh
```

Set `VERSION=v1.2.3` to pin a release and `INSTALL_DIR` (or `SKINT_BIN`) to install elsewhere.

With Go:

```bash
go install github.com/sammcj/skint@HEAD
```

From source (Go version as in `go.mod`):

```bash
git clone https://github.com/sammcj/skint.git
cd skint
make install   # builds and copies to ~/.local/bin
```

## Quick start

```bash
# Launch the interactive TUI to configure a provider
skint

# Use Claude Code with a specific provider
skint use zai

# List configured providers
skint list

# Test provider connectivity
skint test zai
```

## Built-in providers

| Name         | Provider            | Default model        | Category      |
| ------------ | ------------------- | -------------------- | ------------- |
| `native`     | Claude Subscription | (Claude Code's)      | Native        |
| `anthropic`  | Anthropic API       | (Claude Code's)      | Native        |
| `zai`        | Z.AI                | `glm-5.4[1m]`        | International |
| `minimax`    | MiniMax             | `MiniMax-M4[1m]`     | International |
| `kimi`       | Kimi Code           | `k3.1-pro`           | International |
| `moonshot`   | Moonshot AI         | `kimi-k3[1m]`        | International |
| `deepseek`   | DeepSeek            | `deepseek-flash[1m]` | International |
| `openrouter` | OpenRouter          | (you choose)         | International |
| `ollama`     | Ollama              | (you choose)         | Local         |
| `lmstudio`   | LM Studio           | (you choose)         | Local         |
| `llamacpp`   | llama.cpp           | (you choose)         | Local         |

- `native` uses your existing Claude login and needs no config.
- `anthropic` sets `ANTHROPIC_API_KEY` with a key from console.anthropic.com.
- `kimi` uses `https://api.kimi.ai/coding/` and sends its key as `ANTHROPIC_API_KEY`.
- Local defaults: Ollama `http://localhost:11434`, LM Studio `http://localhost:1234`, llama.cpp `http://localhost:9931`.

Custom providers (`skint config add custom`, or `c` in the TUI) must expose the Anthropic Messages API. Claude Code can't talk to OpenAI-compatible endpoints; put a translating proxy such as LiteLLM in front of them.

In the TUI's model field, press `Ctrl+F` to fetch the provider's model list. Models are also fetched when the model field gets focus.

## Commands

```
skint                        Interactive TUI
skint use <provider> [args]  Launch Claude Code with the given provider
skint exec <cmd> [args]      Run any command with provider env vars injected
skint env [provider]         Print shell exports for a provider (--unset to clear them)
skint list                   List configured providers
skint info <provider>        Show provider details
skint test [provider]        Test provider connectivity
skint config [provider]      Configure providers (interactive)
skint config add <provider>  Add a provider
skint config remove <name>   Remove a provider and its stored key
skint status                 Show installation status
skint generate-scripts       Write a skint-<provider> launcher script per provider to the bin dir
skint migrate                Import config from the old bash version
skint uninstall              Remove skint, its config, data, cache and generated scripts
```

Arguments after the provider name go to `claude`, after any `claude_args` set in `config.yaml` (e.g. `claude_args: ["--continue"]`).

`skint env` lets other tools pick up a provider: `eval "$(skint env)"` in a shell profile exports the default provider's variables. Generated scripts embed the provider's API key in plain text (written `0700`).

### Global flags

```
    --config <path>    Config file path
    --bin-dir <path>   Directory for skint and generated scripts (default $SKINT_BIN, else ~/.local/bin)
-v, --verbose          Verbose output
-q, --quiet            Minimal output
-y, --yes              Auto-confirm prompts
    --no-input         Non-interactive mode
    --no-color         Disable colours
    --no-banner        Hide startup banner
    --output <format>  Output format: human (default), json, plain
    --resume <id>      Resume a Claude session by ID
-c, --continue         Continue the most recent Claude session
```

## Configuration

Config lives at `~/.config/skint/config.yaml` (XDG-compliant). API keys are stored in your OS keyring (macOS Keychain, Linux libsecret/kwallet) with an AES-256-GCM encrypted file fallback at `~/.local/share/skint/secrets.enc`.

### Environment variable overrides

| Variable                 | Effect                                            |
| ------------------------ | ------------------------------------------------- |
| `SKINT_DEFAULT_PROVIDER` | Override default provider                         |
| `SKINT_OUTPUT_FORMAT`    | Output format: `human`, `json`, `plain`           |
| `SKINT_FORCE_FILE_STORE` | Use encrypted file store instead of OS keyring    |
| `SKINT_BIN`              | Bin directory (default `~/.local/bin`)            |
| `SKINT_VERBOSE=1`        | Verbose output                                    |
| `SKINT_QUIET=1`          | Minimal output                                    |
| `SKINT_YES=1`            | Auto-confirm prompts                              |
| `SKINT_NO_INPUT=1`       | Non-interactive mode                              |
| `SKINT_NO_BANNER=1`      | Hide banner                                       |
| `SKINT_NO_COLOR`         | Disable colours                                   |
| `NO_COLOR`               | Disable colours                                   |

Overrides apply to that run only and are never written to `config.yaml`.

### Model tiers

Claude Code picks a model per tier: the main model, plus opus, sonnet, haiku (background tasks), fable and subagent. Each provider in `config.yaml` can map these tiers to its own model IDs, label them in Claude Code's `/model` picker, and pass extra variables to `claude`:

```yaml
version: "1.1"
default_provider: zai
providers:
  - name: zai
    type: builtin
    base_url: https://api.z.ai/api/anthropic
    default_model: glm-5.4[1m]
    api_key_ref: keyring:zai
    model_mappings:
      haiku: glm-5.3-flash[1m]
      subagent: glm-5.3-flash[1m]
    model_names:
      opus: GLM 5.4
      haiku: GLM 5.3 Flash
    env:
      CLAUDE_CODE_EFFORT_LEVEL: high
      CLAUDE_CODE_AUTO_COMPACT_WINDOW: "400000"
```

| Setting                      | Claude Code variable                 |
| ---------------------------- | ------------------------------------ |
| `model` / `default_model`    | `ANTHROPIC_MODEL`                    |
| `model_mappings.opus`        | `ANTHROPIC_DEFAULT_OPUS_MODEL`       |
| `model_mappings.sonnet`      | `ANTHROPIC_DEFAULT_SONNET_MODEL`     |
| `model_mappings.haiku`       | `ANTHROPIC_DEFAULT_HAIKU_MODEL`      |
| `model_mappings.fable`       | `ANTHROPIC_DEFAULT_FABLE_MODEL`      |
| `model_mappings.subagent`    | `CLAUDE_CODE_SUBAGENT_MODEL`         |
| `model_names.<tier>`         | `ANTHROPIC_DEFAULT_<TIER>_MODEL_NAME` |

- `model` (your choice) takes precedence over `default_model` (the registry default).
- Unmapped tiers fall back to the provider's main model, so configuring one model covers every tier and Claude Code never asks a third-party endpoint for a `claude-*` model ID it may not serve. The `anthropic` provider has no endpoint of its own, so its unmapped tiers keep Claude Code's defaults and the TUI offers no tier fields for it.
- `subagent` is left unset unless mapped, so each subagent uses its own model: a tier alias such as `haiku` (resolved through the tier mappings) or the main session's model.
- A tier mapped to `""` is left unset, so Claude Code uses its default for it. On a third-party endpoint that default is a `claude-*` ID the endpoint may not serve. In the TUI, enter `-` or pick "Not set" at the top of the picker.
- `model_names` accepts opus, sonnet, haiku and fable.
- `env` is applied last, so it can also override any variable skint sets.
- In the TUI, set tier models on a provider's form under "Main model", or press `m` on a configured provider to edit tiers and their `/model` labels.
- Skint fetches the provider's model list when you reach a model field. Arrow keys and Tab move between fields; press Enter on a model field to open the picker. It starts unfiltered with the current model selected; typing filters it. Typing on the field without opening the picker enters an ID directly. Exact (case-insensitive) matches for the field are listed first as suggested: for a tier, `<tier>`, `claude-<tier>`, `claude-<tier>-latest` and `global-claude-<tier>-latest`; for the main model, the opus and fable names. If the list can't be fetched, or nothing matches, type the model ID; `ctrl+f` retries.
- Enter (on a field other than a model field) or Ctrl+S asks to confirm a save: `y` saves, any other key keeps editing.

### Upgrading

The config schema is version `1.1`. The first time a newer skint loads an older config it:

- refreshes registry defaults you haven't changed (default model, key variable, model mappings, labels)
- keeps a local provider's `base_url`, since it points at your own server, but notes that llama-server now defaults to port 9931
- keeps Kimi's old `https://api.kimi.com/coding/` base URL, Kimi's China endpoint, and notes that overseas accounts should use `https://api.kimi.ai/coding/`
- renames `model_mappings.small` to `haiku`, as `ANTHROPIC_SMALL_FAST_MODEL` is deprecated, and drops other unknown `model_mappings` keys
- flags custom providers with `api_type: openai`, which skint no longer launches
- writes the original to `config.yaml.v1.0.bak`, saves the upgraded file and prints what changed along with the new options above

If the config directory is read-only, skint upgrades in memory on each run and prints a one-line warning. Re-run `skint generate-scripts` afterwards if you use the generated `skint-<provider>` scripts.

### Notes

- A Claude Code `settings.json` `env` block (user, project, local or managed) overrides the environment skint sets. Skint warns at launch when one sets a variable it controls, such as `ANTHROPIC_BASE_URL`.
- Kimi Code takes its key in `ANTHROPIC_API_KEY`, so Claude Code asks once whether to use it. Answer Yes; otherwise it may fall back to your claude.ai login against Kimi's endpoint.
- Local and custom providers without a key get a placeholder token. Without one, Claude Code would send your claude.ai login token to the third-party URL.
- Provider launches remove routing variables from your environment that would bypass the provider (e.g. `CLAUDE_CODE_USE_BEDROCK`, `ANTHROPIC_CUSTOM_HEADERS`).
- `skint env`, generated scripts and provider launches set `SKINT_PROVIDER`. When it's present, native and other-provider launches strip the variables skint exported (including every provider's `env` extras), so a stale `eval "$(skint env)"` can't redirect the session. Without it, your own `ANTHROPIC_*` settings are left alone.

### Sandboxed environments

In sandboxed environments (e.g. nono), the OS keyring is accessed via `securityd` which operates outside the sandbox. To avoid exposing the login keychain, force skint to use the encrypted file store:

    force_file_store: true

Or set `SKINT_FORCE_FILE_STORE=1`. The env var applies only to that run and is never written to `config.yaml`, so set it in your sandbox profile or wrapper for every sandboxed run and keep using the keyring elsewhere. Keys saved to the file store inside the sandbox still work outside it, provided the sandbox sees the same hostname, home directory, numeric user ID and (on Linux) `/etc/machine-id`, which the file store's encryption key is derived from. Each provider has one active key reference, so re-entering a key outside the sandbox changes that reference to the keyring, which sandboxed runs cannot access; it does not remove the previous copy from `secrets.enc`.

Sandbox permissions needed:

- **Launching with existing config and keys:** read access to `~/.config/skint` and `~/.local/share/skint`
- **Adding or changing providers or keys:** write access to both as well (`config.yaml` and `secrets.enc` are rewritten on save)

Keys previously stored in the OS keyring are not read in this mode. Re-enter them (e.g. via `skint config`) so they are saved to the file store.

## Development

```bash
make build      # Build binary
make test       # Run tests
make lint       # golangci-lint and gofmt check
make fmt        # Format code
make deps       # Download and tidy modules
make build-all  # Cross-compile the release binaries (linux-amd64, linux-arm64, darwin-arm64) to dist/
make release    # build-all plus dist/SHA256SUMS
```
