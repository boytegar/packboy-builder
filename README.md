<div align="center">
  <h1>&lt; Packboy ✦ /&gt;</h1>
  <p><strong>Minimal overhead. Maximum agent.</strong></p>
  <p>Small context, native speed, open all the way down.</p>
  <p>
    <a href="https://github.com/boytegar/packboy-builder/releases"><img src="https://img.shields.io/github/v/release/boytegar/packboy-builder?style=flat-square" alt="Release"></a>
    <a href="https://boytegar.github.io/packboy-builder/"><img src="https://img.shields.io/badge/Website-0d9488?style=flat-square" alt="Website"></a>
    <a href="https://boytegar.github.io/packboy-builder/getting-started.html"><img src="https://img.shields.io/badge/Getting%20Started-0d9488?style=flat-square" alt="Getting Started"></a>
    <a href="docs/index.md"><img src="https://img.shields.io/badge/Docs-0d9488?style=flat-square" alt="Docs"></a>
    <a href="https://www.producthunt.com/products/pcb?launch=pcb"><img src="https://img.shields.io/badge/Product%20Hunt-da552f?style=flat-square&logo=producthunt&logoColor=white" alt="Product Hunt"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square" alt="License"></a>
  </p>
  <p>
    <strong>English</strong> · <a href="README.zh.md">简体中文</a>
  </p>
  <p>
    <a href="https://boytegar.github.io/packboy-builder/intro.html"><img src="assets/pcb-intro.gif" alt="Packboy Builder — animated intro" width="100%"></a>
  </p>
  <sub><a href="https://boytegar.github.io/packboy-builder/intro.html">Open the full-quality intro ↗</a></sub>
  <p>
    ⚡ <strong>~0.01s</strong> cold start&nbsp;&nbsp;·&nbsp;&nbsp;📦 <strong>~12 MB</strong> single binary&nbsp;&nbsp;·&nbsp;&nbsp;🪶 <strong>zero</strong> runtime deps
  </p>
</div>

Packboy Builder is an open-source terminal agent runtime: one native Go binary, no Node.js
or Python. Everything the model touches — prompt, tools, providers, extensions —
stays yours to change.

## Why Packboy Builder

Three properties, and Packboy Builder refuses to trade any one of them for the others.

**Small** — ~2.3k tokens of harness reach the model before your first message; the rest of the context window goes to your work. On disk, one 12 MB binary with zero runtime deps — it drops onto a laptop, a CI runner, or a `scratch` container.

**Fast** — ~0.01s cold start, and a full tool-use task returns in ~3.3s end to end. What you wait on is the model, not the client ([benchmark](#benchmark-packboy-builder-vs-claude-code)).

**Open** — plug in models, skills, subagents, and MCP servers; write your own system prompt, autopilot goals, and self-learning strategy; replay any run in `pcb inspector`.

**Minimal overhead, not a minimal agent.**

<sub>*The name — **Packboy Builder**, written **三** ("three") and drawn **☰**. From the Dao De Jing, 三生万物 — "three begets the ten-thousand things": one runtime that becomes any agent, running a three-step loop (reason → act → observe). The command stays `pcb`.*</sub>

## Installation

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1 | iex
```

Start with `pcb`. On first launch, choose a model and add its API key when prompted.

### Upgrade

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash -s upgrade
```

```powershell
# Windows (PowerShell)
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1))) upgrade
```

Or from within the TUI: `pcb update`.

### Uninstall

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash -s uninstall
```

```powershell
# Windows (PowerShell)
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1))) uninstall
```

<details>
<summary><b>Other methods</b></summary>

**Go Install (requires Go 1.25.8+)**

```bash
go install github.com/boytegar/packboy-builder/cmd/pcb@latest
```

**Build from Source**

```bash
git clone https://github.com/boytegar/packboy-builder.git
cd pcb
go build -o pcb ./cmd/pcb
mkdir -p ~/.local/bin && mv pcb ~/.local/bin/
```

**Arch Linux (AUR)**

```bash
yay -S pcb-bin
```

</details>

## Usage

`pcb` launches the interactive TUI. Every other form is a flag or a subcommand on the same binary.

### Launching

```bash
pcb                          # interactive
pcb "explain this function"  # interactive, prompt submitted on launch
pcb --send "message"         # interactive, submitted once the TUI is up
pcb -p "do something"        # print mode (no TUI), pipe-friendly
pcb -c                       # resume the most recent session
pcb -r                       # pick a past session to resume
```

A bare positional message and `--send` both auto-submit on launch; the difference is how the message
arrives. `--send` is the flag form, so it stays unambiguous next to `-r <id>` (where the first
positional is read as a session ID) and can take a pipe: `echo "msg" | pcb --send -`. The bare
`echo "msg" | pcb` path is print mode instead — no TUI.

### Flags

| Flag | What it does |
|---|---|
| `-p, --print <prompt>` | Non-interactive print mode. Prints the response and exits; pairs with piped stdin (`echo "data" \| pcb -p "analyze"`). Mutually exclusive with `--send` |
| `-c, --continue` | Resume the most recent session |
| `-r, --resume [id]` | Select and resume a previous session, or resume a specific `<id>` |
| `--send <message>` | Auto-submit a message when the TUI starts; `--send -` reads it from stdin |
| `--persona <name>` | Activate a persona on startup |
| `--yolo` | Bypass permissions for this launch only — never persisted, so the next launch returns to the approving default |
| `--plugin-dir <path>` | Load plugins from a specific directory |

### Subcommands

| Command | What it does |
|---|---|
| `pcb version [--json]` | Print version, build time, Go version, and commit |
| `pcb update` | Check for a newer release and install it |
| `pcb inspector` | Serve the local transcript inspector for this project's sessions. Read-only; binds `127.0.0.1` on a random port by default (`--addr` to pin, `--no-open` to skip the browser) |
| `pcb agent run` | Run a headless agent: `--prompt`, `--name`, `--model`, `--max-steps` |
| `pcb plugin` | `list` · `install <plugin>@<marketplace>` · `uninstall` · `enable` · `disable` · `validate` · `info` (most take `-s/--scope user\|project\|local`) |
| `pcb mcp` | `add` · `add-json` · `edit` · `list` · `get` · `remove` (stdio, http, or sse via `-t/--transport`) |

Run `pcb <command> --help` for the full flag set of any subcommand.

### Keys

| Key | Action |
|---|---|
| `Enter` | Send the message |
| `Alt+Enter` · `Shift+Enter` · `Ctrl+J` | Insert a newline |
| `Up` / `Down` | Walk input history (opens the queue when one is waiting) |
| `Esc` | Stop the running response |
| `Shift+Tab` | Cycle the operation mode (default → read-only → swarm) |
| `Ctrl+T` | Cycle thinking effort (none · low · medium · high · xhigh) |
| `Alt+T` | Toggle the task list |
| `Ctrl+O` | Expand the current tool result |
| `Ctrl+E` | Expand or collapse everything |
| `Ctrl+C` | Clear the input; stop the response; start a new session — press twice to quit |
| `Ctrl+D` | Exit |
| `Ctrl+L` | Clear the conversation |
| `Ctrl+U` | Clear the queued messages |
| `Ctrl+V` · `Ctrl+Y` | Paste an image from the clipboard |
| `Tab` | Accept the inline prompt suggestion |

### Slash commands

Type `/` in the input box for the live list with fuzzy matching. The built-ins:

| Command | What it does |
|---|---|
| `/models` | Select the model and manage provider connections |
| `/new` | Start a fresh session — persists and closes the current one |
| `/clear` | Clear the chat history |
| `/fork` | Fork the current conversation into a new session |
| `/resume` | Resume a previous session |
| `/name` | Set or change the current session's name |
| `/compact` | Summarize the conversation to reduce context size |
| `/persona` (alias `/identity`) | Switch the active persona |
| `/tools` | Enable or disable tools |
| `/skills` | Manage skill states |
| `/agents` | Manage available agents |
| `/mcp` | Manage MCP servers — add, edit, remove, connect, list |
| `/plugin` | Manage plugins — list, install, marketplace, enable, disable, info |
| `/reload-plugins` | Reload plugins and refresh plugin-backed skills, agents, MCP, and hooks |
| `/think` | Set or cycle thinking effort |
| `/tokenlimit` | Set input/output token budgets for the main agent vs. subagents |
| `/search` | Select the search engine for web search |
| `/config` | Configure appearance and other settings |
| `/init` | Create `AGENTS.md` (or `CLAUDE.md` with `--claude`) and rules |
| `/memory` | View and edit memory files, with `@import` support |
| `/loop` | Schedule recurring or one-shot prompts; manage loop jobs |
| `/goal` | State a goal and let autopilot drive until it's met (`/goal <text>`, `/goal clear`) |
| `/autopilot` | Configure the autopilot copilot — steers, system prompt, mission |
| `/evolve` | Configure self-learning (skills and memory) |
| `/refine` | Review the trajectory and apply evidence-backed updates to harness state — prompts, memories, skills, subagent specs — with rollback |
| `/yolo` | Toggle bypass permissions (`/yolo`, `/yolo on\|off`) |
| `/help` | Show every available command |
| `/quit` | Exit (`/exit` also works) |

Alongside those, the binary ships prompt workflows that expand into a structured instruction
when you invoke them: `/simplify`, `/plan`, `/graph`, and the knowledge-graph series
`/kg-tutor`, `/kg-scope`, `/kg-schema`, `/kg-extract`, `/kg-relations`, `/kg-events`,
`/kg-fuse`, `/kg-eval`, `/kg-rag`.

Anything under `~/.pcb/commands/`, `.pcb/commands/`, or a plugin's `commands/` directory joins
the same list, and same-named commands override the built-ins.

[`docs/guides/getting-started.md`](docs/guides/getting-started.md) · [full slash-command reference](docs/reference/slash-commands.md)

### Configuration

<details>
<summary><b>Credentials</b></summary>

| Service | Variable |
|:--------|:---------|
| **Anthropic** (Claude) | `ANTHROPIC_API_KEY` or [Vertex AI](https://cloud.google.com/vertex-ai/generative-ai/docs/partner-models/claude) |
| **OpenAI** (GPT, o-series, Codex) | `OPENAI_API_KEY`, or a ChatGPT subscription (sign in via `/models`) |
| **Google** (Gemini) | `GOOGLE_API_KEY` |
| **DeepSeek** (DeepSeek V4) | `DEEPSEEK_API_KEY` |
| **Moonshot** (Kimi) | `MOONSHOT_API_KEY` |
| **Alibaba** (Qwen) | `DASHSCOPE_API_KEY` |
| **MiniMax** | `MINIMAX_API_KEY` |
| **Z.ai** (GLM / GLM Coding Plan) | `BIGMODEL_API_KEY` |
| **SenseNova** | `SENSENOVA_API_KEY` |
| **Mimo** | `MIMO_API_KEY` |
| **Volcengine** (Ark) | `VOLCENGINE_API_KEY` |
| **Ollama** (local) | `OLLAMA_BASE_URL` (default `http://localhost:11434/v1`) |
| **Agnes-AI** | `AGNESAI_API_KEY` |
| **Exa** search | _none_ (default) |
| **Tavily** search | `TAVILY_API_KEY` |
| **Brave** search | `BRAVE_API_KEY` |
| **Serper** search | `SERPER_API_KEY` |

</details>

<details>
<summary><b>Config files &amp; layout</b></summary>

Settings load from `~/.pcb/` and `<project>/.pcb/`, with project settings overriding user settings. Project instructions are read from `AGENTS.md`, `CLAUDE.md`, and `.claude/CLAUDE.md` (all present files load; `SAN.md` is not used).

User-level (`~/.pcb/`):

```
providers.json    # Provider connections and current model
settings.json     # Permissions, hooks, env, active persona
skills.json       # Skill states
personas/         # Persona bundles: system prompt parts, skills, settings
skills/           # Custom skill definitions
agents/           # Agent definitions
commands/         # Custom slash commands
plugins/          # Installed plugins
projects/         # Session transcripts + indexes
```

Project-level (`.pcb/`):

```
settings.json       # Permissions, hooks, disabled tools
mcp.json            # MCP server definitions (team shared)
mcp.local.json      # MCP server definitions (personal, git-ignored)
personas/           # Project-scoped persona bundles (override user-level)
agents/*.md         # Subagent definitions
skills/*/SKILL.md   # Skills
commands/*.md       # Slash commands
plugins/            # Project-level plugins
plugins-local/      # Local plugins (git-ignored)
```

</details>

## Benchmark: Packboy Builder vs Claude Code

Compared with [Claude Code](https://claude.ai/code) v2.1.112 on Apple Silicon, same model (`claude-sonnet-4-6`):

| Metric | Packboy Builder | Claude Code | Advantage |
|--------|---------|-------------|-----------|
| Download size | 12 MB | 63 MB (+ Node.js 112 MB) | **5x smaller** |
| Disk footprint | 38 MB | 175 MB | **4.6x smaller** |
| Startup time | ~0.01s | ~0.20s | **20x faster** |
| Startup memory | ~32 MB | ~189 MB | **5.8x less** |
| Simple task | ~2.4s / 39 MB | ~10.4s / 286 MB | **4.3x faster, 7.3x less memory** |
| Tool-use task | ~3.3s / 39 MB | ~26.0s / 285 MB | **7.9x faster, 7.2x less memory** |
| Harness context* | ~2.3k tokens | ~20.9k tokens | **~9x leaner** |

<sub>*Context overhead is system prompt + tool schemas on an empty first turn, measured separately on Packboy Builder v1.22.0 vs Claude Code v2.1.220 — see [method](docs/operations/benchmark.md#7-context-overhead-first-turn). All other rows are from the v1.13.2 / v2.1.112 run.</sub>

Comparable feature sets — the gap is client-side overhead, not capability. [`docs/operations/benchmark.md`](docs/operations/benchmark.md)

## Documentation

- [Documentation Index](docs/index.md) — map of architecture, features, operations, and references
- [Architecture](docs/concepts/architecture.md) — architecture entrypoint and reading order
- [Package Map](docs/reference/package-map.md) — package ownership and dependency boundaries
- [Personas](docs/concepts/persona.md) — bundled system prompt, skills, agents, and settings
- [System Prompt](docs/concepts/harness-channels.md) — Slot model, persona, skill/agent injection
- [Subagents](docs/packages/2-feature/subagent.md) · [Skills](docs/packages/2-feature/skill.md) · [Plugins](docs/packages/2-feature/plugin.md) · [MCP](docs/packages/2-feature/mcp.md)
- [Hooks](docs/packages/2-feature/hook.md) · [Permissions](docs/concepts/permission-model.md) · [Tasks](docs/packages/2-feature/task.md)
- [Inspector](docs/packages/2-feature/inspector.md) — local web UI for transcript replay and debugging
- Per-package design under [`docs/packages/`](docs/packages/) — start at [Package Index](docs/packages/index.md)
