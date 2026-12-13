# Configuration

[Back to docs index](README.md) | [Previous: Install and first run](01-install-and-first-run.md) | [Next: Slash commands](03-slash-commands.md)

## Config file location

By default, sparkle-cli loads config from:

- `~/.config/sparkle-cli/config.yaml`

You can override with:

```bash
sparkle-cli --config /path/to/config.yaml
```

## Minimal example

```yaml
model: ollama/gemma4
providers:
  ollama:
    mode: ollama
    base: http://localhost:11434
    models:
      - gemma4
search_url: https://search.nest.com.ar/search
search_embedding_model: nomic-embed-text
search_query_model: gemma3:270m
logs: false
editor: neovim
theme: default
```

`logs: true` enables per-session debug files named `session-[random].log` in the same directory as your active config file.

Session logs include timestamped entries for:

- `user_input`
- `model_used`
- `prompt_sent_to_model`
- `system_prompt_sent_to_model`
- `llm_full_response`

## Timeouts

Available timeout keys:

- `timeout` (legacy fallback)
- `search_timeout` (web search phase)
- `llm_resolve_timeout` (query rewrite / preparation)
- `llm_timeout` (final model response)

If specific timeouts are omitted, sparkle-cli falls back to defaults and/or legacy `timeout` behavior.

## Environment variable expansion

Config values support environment interpolation with `${VAR}`.

Example:

```yaml
qdrant_api_key: ${QDRANT_API_KEY}
```

## Providers and model selection

Provider-specific settings live under `providers`. Each provider can define
its protocol (`mode`), endpoint (`base`), models and credentials:

```yaml
model: ollama/gemma4

providers:
  ollama:
    mode: ollama
    base: http://localhost:11434
    models:
      - gemma4
  strata:
    mode: openai
    base: https://strata.example/v1
    api_key: ${STRATA_API_KEY}
    models:
      - gpt-4o-mini
```

The `model` value may be qualified as `provider/model`. When selecting a model
from the models popup, the provider is shown in a secondary gray style next to
the model name. Ollama models are loaded from `GET <base>/api/tags`; OpenAI
compatible providers use `GET <base>/models`.

For compatibility, older configurations using `ollama_url`, top-level
`api_key` and an unqualified `model` continue to work when `providers` is not
defined. Provider keys are sent as `Authorization: Bearer <api_key>`. Do not
commit API keys or include them in logs, diagnostics, or error reports.

## Editor selection

Supported values:

- `neovim` (default)
- `vim`
- `vscode` / `visual studio code`
- `emacs`

## Themes

Set the persistent startup theme with `theme` in `config.yaml`:

```yaml
theme: tokyonight-moon
```

Built-in themes:

- `default`
- `tokyonight-night`
- `tokyonight-moon`
- `tokyonight-storm`
- `tokyonight-day`

Use `/themes` to switch the theme for the current session. This runtime selection does not rewrite `config.yaml`.

Custom themes are loaded from the `themes` directory next to the active config file. The filename becomes the theme identifier, so `themes/solarized.yml` is selected with `theme: solarized` or from `/themes`.

Each `.yml` or `.yaml` file must define the complete palette using `#RRGGBB` colors:

```yaml
bg_base: "#002b36"
bg_raised: "#073642"
border: "#586e75"
text: "#fdf6e3"
text_muted: "#93a1a1"
text_subtle: "#839496"
status: "#657b83"
accent: "#268bd2"
accent_soft: "#2aa198"
success: "#859900"
error: "#dc322f"
```

## Slash commands source

You can define commands inline in `commands` and/or in a separate file using:

```yaml
slash_commands_file: ./slash-commands.yaml
slash_commands_dir: ./slash-commands
```

Both sources are merged. Inline `commands` win on collisions.

## Live editing with `/config`

You can edit and reload configuration from inside the TUI:

- Type `/config` and press `Enter`.
- sparkle-cli opens a temporary copy of the active config in your configured editor.
- Save and close the editor to trigger validation.
- If valid, sparkle-cli replaces the active config file and hot-reloads settings immediately.
- If invalid, sparkle-cli keeps the current config unchanged and reports the error.
