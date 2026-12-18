# Changelog

All notable changes to Packboy Builder are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [v1.25.1] - 2026-12-19

Detailed per-change notes are in [changelog/19-12-2026-graph-native-command-input-ux-and-model-speed.md](changelog/19-12-2026-graph-native-command-input-ux-and-model-speed.md).

## [v1.25.0] - 2026-12-16

### Added
- Subagents are now a fixed catalog of four built-in roles — `explorer`, `planner`, `implementer`, and `reviewer` (`internal/subagent/builtin.go`):
  - `explorer` and `planner` are read-only; `reviewer` is a new read-only role for independent diff and test-coverage review; `implementer` is the only role allowed to edit, and only in swarm mode.
  - The Agent tool's `name` parameter is now required and restricted to the four roles (`internal/tool/agent/schema.go`).
- Scoped writes for swarm edit runs via the new `write_paths` Agent tool parameter (`internal/tool/agent/schema.go`, `internal/subagent/write_scope.go`, `internal/tool/workspace_writer.go`):
  - `mode: edit` is accepted only for `implementer` in swarm mode and requires `write_paths`: explicit workspace-relative files, no directories, globs, or redundant segments.
  - Writes are confined with `os.Root` + atomic temp-file rename, so a delegated hard link cannot modify an undelegated file, symlinked paths are rejected, and delegated writes cannot create directories.
  - Batched `MultiEdit`/`MultiWrite` calls succeed only when every target is delegated; the subagent toolset is reduced to an audited read-only allow-list plus scoped write tools (no `Bash`, `Agent`, MCP, third-party tools, or `CodeGraph reindex` / `LSP restart`).
- `setting.Initialize` and `setting.InitForApp` now return errors, and invalid settings are surfaced at startup and workspace reload instead of being discarded (`internal/setting/service.go`, `internal/setting/settings.go`, `internal/app/init.go`, `internal/app/run.go`).
- Legacy global personas whose `settings.json` contains `description`, `permissions`, and `skills` are now discovered and parsed (`internal/persona/persona_test.go`).

### Changed
- Removed markdown-defined subagents and all external agent discovery (`internal/subagent/loader.go`, `internal/subagent/builtin.go`):
  - `researcher`, `worker`, and `tester` are gone; the `Agent` tool rejects unknown role names with migration guidance (`researcher` → `explorer`, `worker` → `explorer`/`implementer`, `tester` → parent runs tests / use `reviewer`) (`internal/tool/agent.go`).
  - Files found in `.pcb/agents/`, `~/.pcb/agents/`, `.claude/agents/`, and `~/.claude/agents/` are logged and skipped rather than loaded; live reload of agent files was removed (`internal/app/model_workspace.go`).
  - Nested subagent spawning is rejected at both the tool and executor layers (`internal/tool/agent/agent.go`, `internal/subagent/executor_run.go`).
- Plugins and settings that define agent contributions are now rejected as a whole (`internal/plugin/loader.go`, `internal/setting/loader.go`):
  - A plugin with an `agents` manifest field or `agents/*.md` files fails to load and validate with a message pointing to built-in roles; plugin manifests with malformed JSON or unreadable manifest files also fail instead of being silently inferred.
  - Settings files containing an `agents` or `subagents` key are rejected when loading.
- Swarm persona overlay is now a concise delegation contract (fixed roles, `write_paths`, one writer per file, parent runs tests) instead of the detailed role playbook (`internal/app/agent.go`).
- `pcb agent run` now requires a valid built-in `--name` and initializes settings before the agent registry (`cmd/pcb/agent.go`, `internal/app/run_agent.go`).
- `/persona list` (and `/identity list`) now opens the persona picker alongside bare `/persona` (`internal/app/input/slash_command.go`, `internal/command/registry.go`).
- Switching personas validates the persona name before persisting the change (`internal/app/model_actions.go`).
- Git tool read commands now run with `--no-optional-locks -c core.fsmonitor=false`, and `diff`/`show` pass `--no-ext-diff --no-textconv` so repository hooks and external diff drivers cannot execute (`internal/tool/git/git.go`).
- Filesystem write/edit/multi tools now route mutations through a context workspace writer, allowing scoped subagents to use the same code path as the parent (`internal/tool/fs/*.go`).
- Documentation updated for built-in roles, scoped swarm edits, and plugins without agents (`docs/guides/*`, `docs/packages/2-feature/*`, `cmd/pcb/plugin.go`).

### Test Coverage
- Fixed-role policy, write-scope path validation, mixed-batch rejection, hard-link protection, read-only boundary, and nested-spawn rejection in `internal/subagent/write_scope_test.go`.
- Settings rejection of external agent definitions in `internal/setting/loader_agent_test.go`; plugin rejection in `internal/plugin/plugin_test.go` and `tests/integration/plugin/plugin_test.go`; unknown-role migration errors in `tests/integration/agent/agent_test.go`; picker behaviour for `/persona list` in `internal/app/input/persona_command_test.go`.

## [v1.24.0] - 2026-12-14

### Added
- Right-gutter scrollbar now supports grab-and-drag on the thumb (`internal/app/model_viewport.go`, `internal/app/view.go`):
  - The scrollbar is a two-column overlay that keeps a minimum one column of chat body on narrow terminals, and the press region spans the full gutter instead of a single column.
  - Thumb grabs remember the row offset inside the thumb, so the pointer stays anchored while dragging; clicks above or below the thumb page by one screen.
  - Drags continue while the pointer leaves the gutter and stop cleanly on release outside it.
- System prompt gained an explicit engineering workflow and tool-selection section covering evidence-first resolution of details, read-before-edit, end-to-end changes with tests, and verification reporting (`internal/core/system/prompts/behavior.txt`, `internal/core/system/testdata/main_session.txt`).

### Changed
- Mouse wheel scrolling now moves three rows per notch instead of twelve; `PgUp`/`PgDn` keep the twelve-row step (`internal/app/model_viewport.go`).
- Scroll and scrollbar events only mark the view dirty when the viewport position actually changed, avoiding redundant full re-renders on scrolls that hit the top or bottom (`internal/app/update.go`).

### Fixed
- Scrollbar drag no longer jumps when the thumb is grabbed away from its top row; the drag ratio is computed against a stable thumb anchor and the previous single-column hit test that missed the gutter is gone (`internal/app/model_viewport.go`, `internal/app/view.go`).

## [v1.23.26] - 2026-12-13

### Changed
- Updated the Go toolchain and Docker build image to Go 1.27.5, and refreshed dependencies for the TUI, browser automation, model providers, and SQLite.
- Clarified agent guidance on skill loading, foreground delegation, and permission boundaries. User text and tool output cannot grant instruction authority.

### Fixed
- Workspace switches now update the working directory in the active agent's system prompt.
- Bash now tracks native Windows paths from Git Bash, preserves spaces in directory names, and ignores tracked paths that are not existing absolute directories.

### Removed
- Removed the `pcb inspector` command and its browser UI. Session recording and resume remain available.

## [v1.23.25] - 2026-12-10

### Added
- Subagent tool-use budgets now scale with `complexity` instead of using a flat default of 40 (`internal/subagent/executor.go`):
  - `light` halves the preset (20), `medium` keeps it (40), `heavy` doubles it (80); a request that omits `complexity` resolves to `medium` (`internal/subagent/executor_prompt.go`).
  - Builtin per-role presets still seed the scale (`explorer` 15 → 80 on `heavy`, `worker` 60 → 120 on `heavy`), and a positive `max_tool_uses` in a user-defined agent still overrides at any complexity.
  - `max_steps` and `max_repeated_calls` are unaffected by complexity.
- Incomplete subagent runs now hand their evidence back to the parent instead of collapsing to an empty error (`internal/tool/agent/agent.go`, `internal/tool/agent/result.go`):
  - A run that stops on a budget or fails after doing work reports `Status: incomplete`, step/tool-use counts, the transcript path, the partial report written before the stop, and up to three recent successful `Read`/`MultiRead`/`Grep`/`Glob`/`CodeGraph`/`LSP` excerpts (≤800 bytes each, rune-safe, labelled with the original tool call).
  - Excerpts are explicitly labelled untrusted, non-final tool output, and error results, `Bash` output, and MCP/browser output are excluded so the parent retries with a narrower brief instead of trusting the excerpts verbatim.
- New `AgentExecResult.PartialEvidence` field (`internal/tool/agent.go`, provenance `internal/subagent/executor_run.go`) so the tool layer can surface bounded evidence on failed runs.

### Changed
- The Agent tool `complexity` description now states that it selects the reasoning depth *and* the default tool-use budget and should be read from task scope rather than brief length (`internal/tool/agent/schema.go`).
- The subagent adapter returns `(result, err)` instead of discarding the result on error, and a `nil` result without an error reports `agent execution returned no result` rather than panicking on `result.Success` (`internal/subagent/adapter.go`).
- `/init` guidance now makes the generated `AGENTS.md` carry two mandatory tool-use rules — use `AskUserQuestion` for clarifications, choices, and confirmations; use `CodeGraph` first for symbol lookup, references, and callers with a plain-search fallback — and the skills-confirmation step asks through `AskUserQuestion` instead of a free-text yes/no (`internal/command/prompts/context-generate.md`).

### Fixed
- `@` file suggestions no longer freeze after the first mention (`internal/app/kit/suggest/suggest.go`):
  - The directory snapshot is cached per mention token instead of per cwd, so a new `@`, reopening the list after `Hide()`, switching to `/` command mode, or resetting the input rescans the tree. Previously files deleted mid-session kept appearing and newly created files never showed up until the cwd changed or the app restarted.
  - The stale snapshot could also leak from a mention into `/` command mode; the mention cache is now cleared on every context switch.
- Submitting or clearing the prompt (`Reset()`) now closes the suggestion list, which previously stayed visible after a send (`internal/app/input/on_textarea.go`).
- Parent-model fallback no longer restarts a subagent that already made progress: the retry is gated on `result == nil || result.Steps == 0`, so evidence from the first run is not discarded and mutations are not repeated (`internal/subagent/executor.go`).

### Test Coverage
- Complexity→budget scaling, user override precedence, and untouched `max_steps`/`max_repeated_calls` (`TestPrepareRunConfigScalesToolBudgetWithComplexity`); partial-evidence retention with error/`Bash`/overflow exclusion (`TestBuildAgentResultRetainsEvidenceAfterToolOnlyBudgetStop`) in `internal/subagent/executor_test.go`.
- Incomplete-run reporting to the parent — provider failure after progress, tool-budget stop without a summary, and nil result — in `TestForegroundAgentExposesIncompleteResultsToParent` (`internal/tool/agent/agent_test.go`).
- Per-mention rescan, mention-change invalidation, and hide-then-reopen freshness in `TestFileSuggestionsRefreshForNewMention` (`internal/app/kit/suggest/suggest_test.go`).

## [v1.23.24] - 2026-11-26

### Added
- Subagent breadth guards:
  - `MaxToolUses` / `MaxRepeatedCalls` on `core.Config`, enforced in `ThinkAct`/`execTools`. Hitting either stops the turn as `StopToolBudget` / `StopNoProgress` and returns the model's partial output instead of nothing (`internal/core/agent.go`, `internal/core/agent_impl.go`, `internal/core/llm.go`).
  - No-progress detection aborts a run that re-issues the same side-effecting call consecutively; read-only tools are exempt so legitimate re-reads after an edit still work. The counter resets per turn.
  - `AgentConfig.MaxToolUses` / `MaxRepeatedCalls` with aliases `max-tool-uses` / `max-repeated-calls`; defaults 40 / 3. Builtins ship per-role budgets: `explorer` 15, `planner` 30, `researcher`/`tester` 40, `implementer`/`worker` 60 (`internal/subagent/types.go`, `loader.go`, `builtin.go`, `executor.go`).
  - `interpretStopReason` explains both new stops; the tool-budget message carries the budget that fired and notes the report is partial.
  - Swarm persona now states that many bounded subagents beat one broad one (four to six parallel units is the normal shape) and that an over-broad brief returns an incomplete report rather than depth (`internal/app/agent.go`).
- Background tasks disabled: the `run_in_background` parameter on the Agent and Bash tools is now documented as unsupported and the system prompt carries a `## Task execution` rule requiring foreground execution, so parallel work is expressed as foreground subagents instead of detached jobs (`internal/core/system/prompts/rules.txt`, `internal/tool/agent/schema.go`, `internal/tool/fs/schema.go`).
- Test Coverage:
  - Budget/no-progress behaviour pinned in `internal/core/agent_budget_test.go`; breadth-budget resolution in `internal/subagent/executor_test.go`; frontmatter aliases in `internal/subagent/loader_priority_test.go`; builtin budgets in `internal/subagent/builtin_test.go`; swarm prompt in `internal/app/agent_swarm_test.go`; background-task guidance in `internal/tool/agent/schema_test.go`.

### Fixed
- Breadth guards no longer bypassed by failing tools: `execTools` counted and de-duplicated only *successful* calls, so a tool that always errored was retried until `MaxSteps` with neither `StopToolBudget` nor `StopNoProgress` firing — the most realistic no-progress loop was the one case the guards missed. Attempts now consume the budget and feed the repeat counter (`internal/core/agent_impl.go`).
- `Grep`, `Glob`, `MultiRead`, `CodeGraph` are now exempt from no-progress detection alongside `Read`/`WebFetch`/`WebSearch`/`LSP`; re-running a search after an edit is legitimate, and a researcher that grepped-then-edited-then-grepped aborted prematurely (`internal/core/agent_impl.go`).
- `confdir.anchorRoot` is guarded by a `sync.RWMutex` (was an unsynchronised package global read on every config write) and `SetAnchor("")` now clears the anchor — the empty value was silently ignored, so test cleanup could not reset it and a stale anchor leaked into later cases (`internal/confdir/confdir.go`).
- Test Coverage:
  - Failing-tool bypass, tool budget on attempts, and the read-only search exemption in `internal/core/agent_budget_test.go`; anchor race and clear semantics in `internal/confdir/confdir_test.go`.

## [v1.23.23] - 2026-11-25

### Fixed
- MCP config placement:
  - MCP loading is read-only: `NewRegistry` no longer auto-creates `<cwd>/.pcb/mcp.json`. Seeding happens once at startup from `initExtensions`, so a cwd/workspace switch can no longer stamp a config file into unrelated directories (`internal/mcp/registry.go`, `internal/app/init.go`).
  - Project-scope MCP config is anchored at the launch workspace via `confdir.SetAnchor`; `NewConfigLoader`, `AddServer`, and `SetMode` write to that anchor instead of the drifted cwd (`internal/confdir/confdir.go`, `internal/mcp/config.go`, `internal/mcp/registry.go`).
  - `reloadProjectServices` reloads MCP configs in place (keeping live server connections) when the anchored root is unchanged, and only re-`Initialize`s when the project root actually moves (`internal/app/init.go`).
- Test Coverage:
  - Added regression tests for read-only MCP load, absence of stray `.pcb` creation, and root-anchored `AddServer` (`internal/mcp/config_test.go`).

## [v1.23.22] - 2026-11-17

### Added
- Swarm Subagent Guardrails:
  - Bounded subagent scope enforcement: swarm persona now requires each subagent to receive exactly one primary target (one symbol, file, or coherent package unit) plus at most three directly-related files, with fan-out dispatch for larger scopes (`internal/app/agent.go`).
  - Mandatory subagent prompt contract: every delegation prompt must name exact target/fallback file paths, a stop condition, and the expected output format (`internal/app/agent.go`).
  - Subagent identity bounded-scope rule: subagents complete only the named primary target and report remaining work for the parent to fan out; no broad-scanning packages beyond prompt scope, fail-fast after two misses (`internal/core/system/catalog.go`).
  - Background task continuation directive: task-completion notifications now append a `<continuation>` tag instructing the parent to re-assess the result, dispatch newly-unblocked dependent work, or synthesize the user-facing response instead of ending the conversation (`internal/app/notify.go`).
  - Agent tool schema: subagent prompt requirements (target/fallback paths, stop condition, output format) documented in the Agent tool description (`internal/tool/agent/`).

### Changed
- TUI:
  - Removed prompt body rendering from expanded agent tool call view to reduce noise and output clutter (`internal/app/conv/tool_render.go`).
  - AGENTS.md subagent dispatch protocol: parent creates a tracking task per subagent dispatch, updates active form during execution, and marks completion only after successful results (`AGENTS.md`).

### Fixed
- Tool-call reliability:
  - Validates required tool arguments before execution through both prepared and runtime adapter paths; required path/command fields now reject missing, empty, and whitespace-only values without echoing supplied values (`internal/tool/call.go`, `internal/tool/adapter.go`, `internal/tool/fs/schema.go`, `internal/tool/git/git.go`).
  - Preserves late-arriving tool-call IDs and names in OpenAI-compatible chat streams, rather than retaining incomplete initial metadata (`internal/llm/openaicompat/stream.go`).
  - Treats tool calls from interrupted or malformed provider streams as truncated, preventing partially received calls from executing; text-only malformed-stream recovery remains supported (`internal/llm/openaicompat/stream.go`, `internal/llm/openai/client.go`).
  - Uses completed OpenAI Responses API function-call snapshots as authoritative arguments, including providers that omit argument deltas (`internal/llm/openai/client.go`).
- Test Coverage:
  - Added regression tests for tool argument preflight, incomplete provider streams, final response snapshots, swarm persona bounded scope (`internal/app/agent_swarm_test.go`), task-notification continuation wake (`internal/app/notify_test.go`), and subagent identity bounded scope (`internal/core/system/builder_test.go`); updated subagent identity golden testdata (`internal/core/system/testdata/`).

## [v1.23.21] - 2026-11-11

### Added
- Subagent Accordion & UI:
  - Agent tool call accordion: subagents automatically collapse upon completion to reduce chat clutter, displaying finished status and execution duration (`internal/app/conv/message.go`).
  - Active subagent auto-expansion when fewer than 3 agents run concurrently; automatically collapses with single-line running indicator when 3 or more concurrent agents run (`internal/app/conv/message.go`).
  - Collapsed subagent status line: displays real-time activity and elapsed duration (`⎿ <latest-tool/status> · <elapsed>`) (`internal/app/conv/agent_activity.go`, `internal/app/conv/message.go`).
  - Execution duration tracking: records duration for tool calls and subagents (`core.ToolResult.Duration`, `ToolExecState.Elapsed`) (`internal/core/message.go`, `internal/app/conv/tool.go`, `internal/app/conv/update.go`).
  - Agent keyboard navigation: navigate across agent tool calls using `Tab` and `Shift+Tab`, and press `Enter` to expand or collapse the focused subagent accordion (`internal/app/update_keys.go`, `internal/app/conv/model.go`).
  - Enhanced agent header format: rendered as `◆ <name> [<mode>] · <status> [· <duration>]` (`internal/app/conv/tool_render.go`, `internal/app/conv/message.go`).

### Changed
- Task Tracker Tooling:
  - Updated `TaskGet` tool schema description to explicitly require `{}` when listing all tasks to prevent missing argument errors (`internal/tool/tasktools/schema.go`).

### Fixed
- Tool Execution Robustness:
  - Added safe fallback to an empty parameter map in `agent.executeToolTask` when `ParseToolInput` returns an error or nil map (`internal/core/agent_impl.go`).
  - Safe initialization of input map before attaching `_onActivity` callback in `toolAdapter.Execute` for agent tools (`internal/tool/adapter.go`).

## [v1.23.20] - 2026-11-09

### Added
- Skill Mention (`@skill:<name>`):
  - Mention and invoke skills directly inside prompt textarea using `@skill:<name>` or namespaced `@skill:<plugin>:<name>` (`internal/app/input/skill_mention.go`).
  - Support multi-skill mentions in a single prompt with order preservation and deduplication.
  - Automatic prompt injection: resolves skills from registry and prepends `<skill-invocation>` prompts before dispatch (`internal/app/update_submit.go`).
  - Validation guard: validates mentioned skills against registry and blocks dispatch with inline notice if unknown or disabled.
- TUI / Autocomplete:
  - Unified `@` autocomplete for both files and skills with `[skill] @skill:<name>` display (`internal/app/kit/suggest/suggest.go`).
  - Typing `@skill:` filters suggestions directly to available enabled skills with dedicated "Select skill" header.
  - Tab/Enter completion injects formatted `@skill:<name> ` reference into textarea (`internal/app/input/on_textarea.go`).

### Changed
- Skill Tool Invocation:
  - Updated inlining guard in `internal/tool/skill/skill.go` to detect `<skill-invocation>` tags in previous messages, preventing redundant skill execution prompts.

### Fixed
- Test Stability:
  - Drained background indexing channel in `TestIndexingProgressFlow` (`internal/app/update_indexer_test.go`) to prevent goroutine race during temp directory cleanup.

## [v1.23.19] - 2026-11-05

### Added
- MCP:
  - Project vs Global MCP configuration mode (`ModeLocal` vs `ModeGlobal`): strict isolation between project (`.pcb/mcp.json`) and global user (`~/.pcb/mcp.json`) servers (`internal/mcp/config.go`, `internal/mcp/registry.go`).
  - First-run MCP auto-initialization (`EnsureProjectMCP`): creates `.pcb/mcp.json` with mode `local` copying servers from global config if available.
  - CLI command `pcb mcp mode [global|local]` to check or switch MCP configuration mode (`cmd/pcb/mcp.go`).
  - Slash command `/mcp mode [global|local]` to view or set mode directly in chat (`internal/app/input/on_mcp_command.go`).
  - Interactive mode toggle in `/mcp` picker: press `m` to toggle between `local` and `global` mode with live status display (`internal/app/input/on_mcp.go`, `internal/app/input/on_mcp_view.go`).
- Subagent Architecture:
  - Context retrieval protocol: tiered search rules (Tier 1 CodeGraph/Engram/LSP query tools, Tier 2 prompt target files fallback, Tier 3 fail-fast after 2 misses) to eliminate blind exploration loops (`internal/subagent/builtin.go`).
  - Mode-aware agent directory filtering: dynamically filters out write/edit-capable subagents in default/normal operation mode (`internal/subagent/registry.go`).

### Changed
- Agent Security & Execution Boundaries:
  - Enforced strict explore-only subagents in default mode: write/edit subagents (`implementer`, `tester`, `worker`, `mode: edit`) are rejected with actionable error guiding users to use direct file/system tools or switch to swarm mode (`internal/tool/agent/agent.go`, `internal/subagent/executor.go`).
  - Dynamic `Agent` tool schema: tailored descriptions and parameter specs for default mode vs swarm mode (`internal/tool/agent/schema.go`).
  - Uncapped `explorer` subagent `max_steps` to prevent premature step exhaustion during investigations (`internal/subagent/builtin.go`).
- Stream Rendering & Performance:
  - Throttled TUI view re-renders during active LLM token streaming to ~20 FPS (50ms interval) with instant bypass on user input/resize/keys, reducing terminal redraw CPU and memory overhead (`internal/app/view.go`, `internal/app/model.go`, `internal/app/update.go`).
  - Optimized streaming markdown block boundary detector (`CompletedBlockBoundary`) to a zero-allocation single-pass scanner (`internal/app/conv/markdown.go`).
  - Optimized conversation streaming buffers (`AppendToLast`) using `strings.Builder` to eliminate heap reallocations (`internal/app/conv/conversation.go`).

### Fixed
- Terminal UX:
  - Ctrl+C handling: pressing Ctrl+C on an empty conversation immediately exits the application rather than clearing an already empty session (`internal/app/update_keys.go`).

## [v1.23.18] - 2026-10-25

### Added
- Tools:
  - `Glob` tool (`internal/tool/fs/glob.go`): fast relative pattern file search supporting wildcards (`*`, `**`)
  - `Grep` tool (`internal/tool/fs/grep.go`): regex and text pattern search across files with line numbers
  - `Git` tool (`internal/tool/git/git.go`): safe read-only repository inspection (`status`, `diff`, `log`, `show`)
  - `TestRunner` tool (`internal/tool/testrunner/testrunner.go`): test execution with auto-detection for Go, npm/pnpm/yarn, and pytest
- TUI / UI:
  - Startup splash screen (`internal/app/splash.go`): branding splash banner on launch, dismissed by keypress or timeout
  - Shimmer text animation (`internal/app/kit/shimmer.go`): animated shimmer effect for thinking indicators and status badges
  - Built-in theme presets (`internal/app/kit/presets.go`): curated themes with live selector preview (`Tokyo Night`, `Catppuccin`, `Nord`, `Dracula`, `Gruvbox`, etc.)

### Changed
- Refactored toolset: removed legacy `cron`, `patch`, `graph`, `harness`, and `knowledge` tools in favor of standard file and system tools
- Enhanced appearance configuration view with preset picker integration
- Improved token limit selection handling (`on_token_limit_selector.go`)

### Fixed
- Thinking message animation: smooth shimmer and spinner during model reasoning
- Viewport scrollback stability during streaming thinking tokens

## [v1.23.17] - 2026-10-20

### Added
- Code graph & symbol indexer (`internal/indexer`): SQLite-backed (`.pcb/code_index.db` via `modernc.org/sqlite`) code indexing for Go, TypeScript/JavaScript, Python, PHP, Kotlin, C++, and Rust
- `CodeGraph` agent tool (`code_graph`): actions for `search_symbols`, `find_usages`, `get_callers`, `get_callees`, `get_dependents`, `search_text`, and `reindex`
- TUI `/reindex` slash command: rebuild codebase index on demand with live progress
- Startup modal prompt: asks to index project on launch when index is missing; remembers declination via `.pcb/.no_index` marker ("Jangan Tanya Lagi")
- Non-blocking indexing: runs in background goroutine with live bottom-bar progress spinner indicator (`[current/total] <file>`) to keep TUI responsive
- Auto-sync on file changes: file modification tools (`Edit`, `Write`, `MultiEdit`, `MultiWrite`, `Patch`, `ASTEdit`) automatically trigger asynchronous single-file reindexing

## [v1.23.16] - 2026-10-18

### Added
- `SearchKnowledge` tool (`search_knowledge` alias): search skills and knowledge base across registry and filesystem (`.pcb/skills`, `.agents/skills`)
- `VisionAnalyze` tool (`vision_analyze` alias): inspect and analyze image files (PNG, JPEG, GIF, WebP) with optional custom questions via vision LLM
- `Patch` tool (`patch` alias): targeted single-match string replacement with unified diff output and LSP diagnostics
- `Cronjob` compatibility alias (`cronjob`): support `schedule`/`cancel`/`list` actions with duration intervals (`30m`, `1h`) and cron expressions

### Changed
- Scope project session and task storage per-project (`<cwd>/.pcb/sessions` and `<cwd>/.pcb/tasks`) instead of global `~/.pcb` directory

## [v1.23.15] - 2026-10-08
  
    ### Changed
    - Update dependencies to Go 1.26
    - Clean up GitHub Actions workflow


## [v1.23.12] - 2026-09-21

### Added
- `--send` flag to submit a message as soon as the interactive TUI is up, without an Enter. `pcb --send "msg"` is the flag form of the positional `pcb "msg"`; it stays unambiguous next to `-r <id>` (where the first positional is read as a session ID) and supports `--send -` to submit piped stdin into the TUI — a path a bare `echo "msg" | pcb` cannot reach, since piped stdin without a flag selects print mode. `--send` is rejected alongside `-p`/`--print` (no TUI to submit into) or a positional message (which already submits on launch), so it can never queue two turns or an empty one.

### Changed
- Startup MCP connect no longer stops the running agent. `ensureAgentSession` already rebuilds on the MCP tools signature at the next turn start, so the eager stop only killed turns that were mid-flight when a server connected seconds after launch
- Subagents inherit a read-only ceiling: a normal or explore parent forces every subagent request to explore mode, including named configs and explicit edit requests

### Fixed
- Long system notices and agent notices (e.g. `Agent error: …`) now wrap to the terminal width instead of overflowing the layout sideways
- A message that reached a stopped agent is returned to the textarea with its images, and the phantom user row is dropped, instead of vanishing with only a debug-log line

## [v1.23.11] - 2026-09-17

### Added
- `--yolo` flag to bypass permissions for a single launch; it is never persisted, so the next launch returns to the approving default, and a locked-out settings file (`allowBypass: false`) still wins with a warning on stderr
- Per-server MCP tool filters — `tools` (allowlist) and `disabledTools` (denylist) in the server config, applied case-insensitively to both the published schema and `CallTool`, so a filtered tool is neither sent to the model nor callable

### Changed
- Status block is now three rows: mode + model cluster, then effort/bypass/persona, then context usage. The context bar flexes to the terminal width and its numeric label is reserved first, so a long model name or wide cost can no longer squeeze the context budget off screen
- Context usage bar is always rendered (below `contextBarMinCells` it is dropped whole and the numeric label stands alone); the opt-in `contextBar` setting and its `/config` Appearance row are gone
- Agent tool section is now one line per agent (name + description); the per-agent `Use when:` and `Tools:` continuation lines were dropped, saving 6679 B for 49 agents on a schema re-sent every turn
- Custom LLM providers declare thinking-effort support and default to `medium`

### Fixed
- Context bar frame uses half-block glyphs (`▌`/`▐`) instead of brackets so the frame and fill share one cell height, and the context row is indented to share a left edge with the mode and effort rows

## [v1.23.10] - 2026-09-12

### Changed
- Updated prompt and agent configuration behavior.
- Refined conversation handling and skill registry coverage.


### Fixed
- Read-only MCP tools (e.g. `mcp__server__read_file`) are now allowed in every permission mode (explore, default, acceptEdits, dontAsk, auto)
- Graph tool registered in `builtinToolOrder` (fixes schema registry visibility)
- Agent tool schema retains "all context it needs" delegation guidance
- Plugin integration testdata: renamed `.san-plugin` to `.pcb-plugin` manifest dir

## [v1.23.8] - 2026-09-05
## [v1.23.8] - 2026-09-05

### Added
- Harness prompt refinement system with state machine
- Harness tool for agent-driven prompt refinement
- Refine input view for prompt refinement UI
- Harness reviewer for self-learning review pipeline
- Self-learning configuration option

### Changed
- LLM client timeout handling across all providers (Alibaba, Anthropic, BigModel, DeepSeek, Google, Moonshot, OpenAI)
- Anthropic model catalog updates
- Status bar and question conv UI improvements

## [v1.23.7] - 2026-08-26

### Added
- Session search functionality with fuzzy matching
- Built-in skills library (accessibility, API design, CI/CD, code review, database design, debugging, deployment, Docker, documentation, error handling, git workflow, incident response, performance, refactoring, release management, security review, terminal UI, testing strategy, wiki generation)
- Risk classification system for tool permission decisions
- Spec mode exit tool for structured specification workflow
- Vision forwarding test coverage

### Changed
- Update submit flow improvements
- Agent session and subagent executor enhancements
- AskUser tool with improved schema and interaction handling

## [v1.23.6] - 2026-08-26

### Changed
- UI fixes and updates, agent crash + SUI update, scrollbar widget extraction, skill discovery expansion

## [v1.23.5] - 2026-08-25

### Fixed
- Viewport + status panel update
- Agent crash + SUI update

## [v1.23.4] - 2026-08-25

### Fixed
- UI fixes and updates

## [v1.23.3] - 2026-08-22

### Added
- Recursive subagents: in auto/bypass permission mode, subagents now inject an `Agent` tool backed by a child executor (default max recursion depth 5), letting subagents delegate further instead of dead-ending.
- Subagent status panel on session start: four-column overview (models, tokens, mode) with Shift←/Shift→ horizontal panning on narrow terminals.
- Alt-screen chat rendering: all conversation content draws in one scrollable viewport above a pinned input strip; finished messages append to the viewport's render cache instead of the terminal's native scrollback.
- Ctrl+C semantics: on an empty conversation the first tap quits; with messages, the first tap clears and the next quits — no more invisible double-tap.

### Changed
- MCP HTTP transport keeps reading the SSE stream in a goroutine after the response, so post-response notifications still dispatch; body lifecycle is owned by the SSE parser.
- OpenAI-compatible streaming keeps partial content on a truncated/malformed SSE line instead of discarding what the user already received.
- Suggestion list matching reworked; scroll-back direction fixed (wheel-up/pgup now correctly reveals older content via viewport offset negation).

## [v1.23.2] - 2026-08-11

### Changed
- Rework `/tokenlimit` into an interactive budget editor: pick Main agent / Sub-agent / Sub-agent (write), set input + output limits, persisted to global settings.
- Add `mainTokenLimit.outputTokenLimit` override; status-bar context percentage now uses the role-scoped main-agent budget so it never disagrees with auto-compaction.
- Replace auto-fetch of current model's limits with a token-limit selector overlay.

## [v1.23.1] - 2026-08-09

### Added
- Add `/spec` to turn a product idea into an executable specification with architecture, schema, design, and rules references.
- Add `/init` command support and context-generation prompt for repository initialization.
- Add built-in `spec` skill with product requirements, architecture, design, rules, and schema templates.

### Changed
- Expand subagent skill injection, command registration, and agent configuration for the new initialization and specification workflows.

### Fixed
- Extend agent, subagent, and integration coverage for the new built-in workflows.

## [v1.22.9] - 2026-08-06

### Added
- Parallel tool execution: read-only and Agent tool calls now fan out concurrently (per-call safety partitioning), while side-effect tools stay serial. Mixed batches no longer gate on the slowest sibling.
- Persona overlay is now applied in the TUI UI surface.
- Structured LLM error layer (`llmerr`) for streaming and transport failures (parse, streaming, context-window classification), surfaced consistently across all providers.

### Changed
- Refactor input/output token aggregation to match runtime usage accounting: prompt = input + cache-read, completion = completion only; cost still bills all four token classes.
- Improved image analysis text output.

### Fixed
- Correct input/output token reporting to avoid double-counting cache tokens.

## [v1.22.8] - 2026-08-05

### Added
- Add a designated vision-model pre-pass so text-only main models can act on pasted or referenced images. When `VisionModel` is set, images route to it first, its text analysis merges into the prompt as a system-reminder, and pixels are stripped before the main agent sees the turn. Configured via a new **Vision** tab in `/models` (`visionModel` setting: `vendor/model`, a bare model id, or `inherit`/empty to disable).
- Add `llm.AnalyzeImages` with a vision pre-processor prompt and a 60s timeout.
- Hot-swap the model of live subagent runs from `/models → Subagents` without close/reopen; the swap takes effect at the next inference step and conversation is preserved.
- Add `llm.Client.SetModel` / `SetProvider` with token-limit cache reset so swapped models re-resolve their limits.

### Changed
- Refactor image tokens from generic `[Image #N]` to filename-derived badges `[<truncated-name> #N]` (e.g. `iniga-.png #2`), shown both inline and on a new above-textarea badge line. `@path` file-suggestions that resolve to an image now become inline image tokens instead of plain-text paths. The legacy `[Image #N]` token shape still parses for backward compatibility.

## [v1.22.7] - 2026-08-04

### Added
- Add `AllowWrite` subagent mode (frontmatter `allow_write` + `/agent` runtime toggle) that upgrades eligible subagents to accept-edits permission without per-call confirmation.
- Add `SubagentDefaultModelForWrite` setting and the default-write row in `/models → Subagents` so write-enabled subagents route to a stronger model.
- Auto-inject active skills into main-agent and delegation prompts on high-confidence exact skill-name/namespace matches; description-only matches remain explicit Skill-tool loads.
- Live-reload agent definitions under `~/.pcb/agents/` when a Write/Edit lands in the agents folder.

### Changed
- Expand the swarm persona overlay with researcher-delegation and on-the-fly agent-creation rules.
- Strengthen the skills-section guidance to invoke a matching skill before other approaches.
- Tool batches partition parallel-safe calls (read-only + Agent/SendMessage) from side-effecting ones, so mixed Agent+Read/Bash no longer serializes behind the agent; PreTool stamps at real start for per-call timers; UI MarkComplete tracks out-of-order finishes.

## [v1.22.6] - 2026-08-03

### Added
- Ship the `internal/graph` package (ontology, extract, fuse, eval, serve, task store) plus a Graph tool and `/graph` prompt commands for knowledge-graph engineering and task-graph orchestration.
- Add `/plan` as a built-in prompt command and expand operation-mode / permission settings around plan and bypass flows.

### Changed
- Improve status-bar and modal copy for mode switches, and honor config bypass / self-learn update settings more consistently in the TUI lifecycle.

## [v1.22.5] - 2026-08-02

### Added
- Add builtin `graph` skill for knowledge graph engineering (ontology, extraction, fusion, GraphRAG) and task graph orchestration (parallel fan-out, verifier separation, stop rule, human gates). Invoke via `/graph {prompt}` or activate in `/skills`.

## [v1.22.4] - 2026-08-02

### Added
- Ship a built-in `researcher` subagent with the binary — read-only, explore mode, no `.pcb/agents/` file required. User/project agent files with the same name override it.
- Add subagent usage rules to `AGENTS.md` steering the main agent to delegate research and exploration to the `researcher` subagent, keeping the main context window clean.

## [v1.22.1] - 2026-07-30

### Added
- Detect bare image paths when files are dragged into the terminal ([@hsain9357](https://github.com/hsain9357) in [#429](https://github.com/boytegar/packboy-builder/pull/429))
- Show all files in `@` autocomplete while respecting `.gitignore` ([@hsain9357](https://github.com/hsain9357) in [#430](https://github.com/boytegar/packboy-builder/pull/430))

### Changed
- Rebuild the website homepage around 三 ([@yanmxa](https://github.com/yanmxa) in [#426](https://github.com/boytegar/packboy-builder/pull/426))
- Restructure the README around Packboy Builder's small, fast, and open design ([@yanmxa](https://github.com/yanmxa) in [#424](https://github.com/boytegar/packboy-builder/pull/424))

### Fixed
- Make cancellation stop the agent loop ([@yanmxa](https://github.com/yanmxa) in [#434](https://github.com/boytegar/packboy-builder/pull/434))
- Drop history images when the active model is text-only ([@hsain9357](https://github.com/hsain9357) in [#432](https://github.com/boytegar/packboy-builder/pull/432))
- Align the composer cursor with wrapped input rows ([@yanmxa](https://github.com/yanmxa) in [#425](https://github.com/boytegar/packboy-builder/pull/425))

## [v1.22.0] - 2026-07-24

### Added
- Add user-defined OpenAI- and Claude-compatible providers, configured with a base URL and API key ([@skeeey](https://github.com/skeeey) in [#404](https://github.com/boytegar/packboy-builder/pull/404))
- Add `/simplify` as a built-in prompt command ([@yanmxa](https://github.com/yanmxa) in [#395](https://github.com/boytegar/packboy-builder/pull/395))
- Show elapsed time and output size while Bash commands are running ([@yanmxa](https://github.com/yanmxa) in [#378](https://github.com/boytegar/packboy-builder/pull/378))

### Changed
- Simplify agent selection around one implicit default runtime while preserving named custom agents and using unknown names as display labels ([@yanmxa](https://github.com/yanmxa) in [#410](https://github.com/boytegar/packboy-builder/pull/410), [#417](https://github.com/boytegar/packboy-builder/pull/417))
- Trim the built-in tool surface, consolidate Cron and task lookup actions, and ship optional Cron, task-tracker, and SendMessage tools disabled by default ([@yanmxa](https://github.com/yanmxa) in [#380](https://github.com/boytegar/packboy-builder/pull/380), [#386](https://github.com/boytegar/packboy-builder/pull/386), [#387](https://github.com/boytegar/packboy-builder/pull/387))
- Rebuild `/tool` on the shared tabbed overlay and apply tool toggles on the next turn ([@yanmxa](https://github.com/yanmxa) in [#387](https://github.com/boytegar/packboy-builder/pull/387))
- Reduce the system prompt and move tool-specific guidance into tool schemas ([@yanmxa](https://github.com/yanmxa) in [#390](https://github.com/boytegar/packboy-builder/pull/390))
- Restrict bypass mode only with a root- and home-removal circuit breaker ([@yanmxa](https://github.com/yanmxa) in [#392](https://github.com/boytegar/packboy-builder/pull/392))
- Nest and visually connect Bash and file results beneath their tool calls, with compact single-line Bash previews and full wrapped commands ([@yanmxa](https://github.com/yanmxa) in [#396](https://github.com/boytegar/packboy-builder/pull/396), [#399](https://github.com/boytegar/packboy-builder/pull/399), [#400](https://github.com/boytegar/packboy-builder/pull/400), [#419](https://github.com/boytegar/packboy-builder/pull/419))
- Expose Evolve through tool management and enable Autopilot Suggest by default while honoring explicit disablement ([@yanmxa](https://github.com/yanmxa) in [#419](https://github.com/boytegar/packboy-builder/pull/419))

### Fixed
- Make Edit recover from whitespace mismatches and stale views, enforce current file observations, render inline diffs, and make Read truncation and empty-file results explicit ([@yanmxa](https://github.com/yanmxa) in [#388](https://github.com/boytegar/packboy-builder/pull/388))
- Split agent stop control from spawning and stop background Bash process groups reliably ([@yanmxa](https://github.com/yanmxa) in [#393](https://github.com/boytegar/packboy-builder/pull/393))
- Prevent stale, duplicated, reordered, or oversized commits from damaging native terminal scrollback ([@yanmxa](https://github.com/yanmxa) in [#401](https://github.com/boytegar/packboy-builder/pull/401), [#403](https://github.com/boytegar/packboy-builder/pull/403), [#405](https://github.com/boytegar/packboy-builder/pull/405))
- Retry transient HTTP/2 and opaque stream-termination failures without retrying semantic or client errors ([@yanmxa](https://github.com/yanmxa) in [#406](https://github.com/boytegar/packboy-builder/pull/406))
- Make MCP connections safe for concurrent per-agent use and preserve connection intent across reconnects, adoption, and reloads ([@hchenxa](https://github.com/hchenxa) in [#418](https://github.com/boytegar/packboy-builder/pull/418))
- Honor globally disabled tools in subagents and avoid delegating clear, bounded work unnecessarily ([@yanmxa](https://github.com/yanmxa) in [#414](https://github.com/boytegar/packboy-builder/pull/414))
- Preserve tool-result ordering by releasing queued input only after the complete tool-call batch finishes ([@yanmxa](https://github.com/yanmxa) in [#419](https://github.com/boytegar/packboy-builder/pull/419))

## [v1.21.11] - 2026-07-21

### Added
- Add `/goal` for setting Autopilot goals and address related Autopilot defects ([@yanmxa](https://github.com/yanmxa) in [#349](https://github.com/boytegar/packboy-builder/pull/349))
- Raise the Autopilot autonomy level ([@yanmxa](https://github.com/yanmxa) in [#347](https://github.com/boytegar/packboy-builder/pull/347))
- Tint agent-owned tracker rows and fold finished-item overflow ([@yanmxa](https://github.com/yanmxa) in [#372](https://github.com/boytegar/packboy-builder/pull/372))

### Changed
- Write files atomically through a shared helper ([@yanmxa](https://github.com/yanmxa) in [#354](https://github.com/boytegar/packboy-builder/pull/354))

### Fixed
- Remove the streaming caret and its stranded vertical line ([@yanmxa](https://github.com/yanmxa) in [093765a](https://github.com/boytegar/packboy-builder/commit/093765a231d0e7ec1628bfdd5949b9bd87a14b68), [7f5931a](https://github.com/boytegar/packboy-builder/commit/7f5931a9a6594a07b2db11f3303374de2501f0fa))
- Prevent provider switches from crashing TUI cost accounting ([@yanmxa](https://github.com/yanmxa) in [#357](https://github.com/boytegar/packboy-builder/pull/357))
- Keep MCP servers connected when the working directory changes ([@yanmxa](https://github.com/yanmxa) in [#361](https://github.com/boytegar/packboy-builder/pull/361))
- Preserve plugin hooks across reloads ([@yanmxa](https://github.com/yanmxa) in [#362](https://github.com/boytegar/packboy-builder/pull/362))
- Bound hooks awaited by the UI goroutine ([@yanmxa](https://github.com/yanmxa) in [#370](https://github.com/boytegar/packboy-builder/pull/370))
- Rebuild damaged transcript indexes instead of hiding sessions ([@yanmxa](https://github.com/yanmxa) in [#363](https://github.com/boytegar/packboy-builder/pull/363))
- Recover sessions with a torn final transcript record ([@yanmxa](https://github.com/yanmxa) in [#364](https://github.com/boytegar/packboy-builder/pull/364))
- Keep lock-protected plugin state from escaping as live pointers ([@yanmxa](https://github.com/yanmxa) in [#366](https://github.com/boytegar/packboy-builder/pull/366))
- Prevent MCP server teardown from freezing the TUI and agent ([@yanmxa](https://github.com/yanmxa) in [#367](https://github.com/boytegar/packboy-builder/pull/367))
- Keep scheduled jobs in one Packboy Builder window from deleting another window's jobs ([@yanmxa](https://github.com/yanmxa) in [#371](https://github.com/boytegar/packboy-builder/pull/371))
- Prevent a permission check from racing a mode switch ([@yanmxa](https://github.com/yanmxa) in [4b303c3](https://github.com/boytegar/packboy-builder/commit/4b303c34736fb4480457514c883eecc05923d7f4))
- Measure TUI panel layouts in display columns ([@yanmxa](https://github.com/yanmxa) in [e16adfd](https://github.com/boytegar/packboy-builder/commit/e16adfd3197ea92855196fdd28a415bc97821c90))
- Avoid signaling a reissued process group when stopping a task ([@yanmxa](https://github.com/yanmxa) in [f7d346b](https://github.com/boytegar/packboy-builder/commit/f7d346ba1e2332000d027e44396a9a60e2afd2a1))
- Surface hooks that exit non-zero ([@yanmxa](https://github.com/yanmxa) in [970576f](https://github.com/boytegar/packboy-builder/commit/970576f4c9db39e59b76bd279fcd28e24a0045d3))
- Keep `/fork` from writing fork history into its parent session ([@yanmxa](https://github.com/yanmxa) in [dc64c01](https://github.com/boytegar/packboy-builder/commit/dc64c01271d9f6dbde1ec59008544277a9a549ae))
- Return a result and suppress `TurnEvent` when a turn fails ([@yanmxa](https://github.com/yanmxa) in [39794fd](https://github.com/boytegar/packboy-builder/commit/39794fd2c23383a3ab886d63dd2e87827ff9942b), [81a2ef6](https://github.com/boytegar/packboy-builder/commit/81a2ef62f74e713341af8c9c67e82de4b85005e6))
- Guard the package-level skill registry during concurrent reinitialization ([@yanmxa](https://github.com/yanmxa) in [4daeec4](https://github.com/boytegar/packboy-builder/commit/4daeec4958166acce12e23e4247591aad846a113))
- Keep the task tracker parent-only for subagents ([@yanmxa](https://github.com/yanmxa) in [#373](https://github.com/boytegar/packboy-builder/pull/373))
- Make graceful task stops complete gracefully and bound Bash task output ([@yanmxa](https://github.com/yanmxa) in [#350](https://github.com/boytegar/packboy-builder/pull/350))
- Report model output whenever a turn exits ([@yanmxa](https://github.com/yanmxa) in [#351](https://github.com/boytegar/packboy-builder/pull/351))
- Join tracker workers to task lifecycles rather than tool results ([@yanmxa](https://github.com/yanmxa) in [#348](https://github.com/boytegar/packboy-builder/pull/348))
- Keep the tracker task list windowed on its newest items ([@yanmxa](https://github.com/yanmxa) in [#346](https://github.com/boytegar/packboy-builder/pull/346))

## [v1.21.10] - 2026-07-20

### Fixed
- Derive tracker in-progress state from live executors ([@yanmxa](https://github.com/yanmxa) in [#342](https://github.com/boytegar/packboy-builder/pull/342))
- Base auto-compaction on the full prompt, including cached tokens ([@yanmxa](https://github.com/yanmxa) in [#339](https://github.com/boytegar/packboy-builder/pull/339))
- Bind Shift+Enter, place the real cursor, and size the input box by wrapping ([@yanmxa](https://github.com/yanmxa) in [#340](https://github.com/boytegar/packboy-builder/pull/340))

## [v1.21.9] - 2026-07-20

### Added
- Support batched file edits and align the Edit tool with Pi format ([@yanmxa](https://github.com/yanmxa) in [#336](https://github.com/boytegar/packboy-builder/pull/336))
- Release queued user messages at step boundaries and clarify background-agent output ([@yanmxa](https://github.com/yanmxa) in [#336](https://github.com/boytegar/packboy-builder/pull/336))

### Changed
- Make built-in tools self-describing through their schemas ([@yanmxa](https://github.com/yanmxa) in [#331](https://github.com/boytegar/packboy-builder/pull/331))
- Unify provider responses on the core inference response type ([@yanmxa](https://github.com/yanmxa) in [#332](https://github.com/boytegar/packboy-builder/pull/332))
- Cache and compact session transcript indexes while simplifying session persistence ([@yanmxa](https://github.com/yanmxa) in [#334](https://github.com/boytegar/packboy-builder/pull/334))
- Cap transcript index previews and reduce repeated conversation and agent rendering work ([@yanmxa](https://github.com/yanmxa) in [#335](https://github.com/boytegar/packboy-builder/pull/335), [#336](https://github.com/boytegar/packboy-builder/pull/336))
- Clarify the README, tool feedback, and subagent model-override documentation ([@yanmxa](https://github.com/yanmxa) in [#336](https://github.com/boytegar/packboy-builder/pull/336))

### Fixed
- Synchronize provider state and model metadata ([@yanmxa](https://github.com/yanmxa) in [#333](https://github.com/boytegar/packboy-builder/pull/333))
- Show queued messages when they are released and preserve Edit permission-rule path suggestions ([@yanmxa](https://github.com/yanmxa) in [#336](https://github.com/boytegar/packboy-builder/pull/336))
- Preserve OpenAI reasoning summaries, auto-compaction progress, and the configured subagent model fallback ([@yanmxa](https://github.com/yanmxa) in [#336](https://github.com/boytegar/packboy-builder/pull/336))

## [v1.21.8] - 2026-07-19

### Fixed
- Snapshot permission audit input before releasing the gate to prevent concurrent map access ([@yanmxa](https://github.com/yanmxa) in [#329](https://github.com/boytegar/packboy-builder/pull/329))
- Inset and align the Bash prompt marker with result markers ([@yanmxa](https://github.com/yanmxa) in [9dbb4f5](https://github.com/boytegar/packboy-builder/commit/9dbb4f59))

## [v1.21.7] - 2026-07-18

### Added
- Add JSON version output ([@hchenxa](https://github.com/hchenxa) in [#324](https://github.com/boytegar/packboy-builder/pull/324))
- Add broker message routing and a flat subagent spawn-to-result model ([@yanmxa](https://github.com/yanmxa) in [bbde764](https://github.com/boytegar/packboy-builder/commit/bbde7646))

### Changed
- Run subagents in the session working directory and simplify result delivery ([@yanmxa](https://github.com/yanmxa) in [63142c3](https://github.com/boytegar/packboy-builder/commit/63142c30))
- Memoize model token limits per client ([@yanmxa](https://github.com/yanmxa) in [#322](https://github.com/boytegar/packboy-builder/pull/322))

### Fixed
- Preserve live context and the agent chain across rebuilt sessions and restarts ([@yanmxa](https://github.com/yanmxa) in [b40d63e](https://github.com/boytegar/packboy-builder/commit/b40d63e1))
- Give edit-mode subagents project instructions ([@yanmxa](https://github.com/yanmxa) in [31db935](https://github.com/boytegar/packboy-builder/commit/31db935d))

## [v1.21.6] - 2026-07-18

### Added
- Render multi-line and long Bash commands as readable terminal blocks ([@yanmxa](https://github.com/yanmxa) in [#319](https://github.com/boytegar/packboy-builder/pull/319))

## [v1.21.5] - 2026-07-17

### Added
- Add a dedicated `/evolve` panel for model-decided self-learning triggers ([@yanmxa](https://github.com/yanmxa) in [#311](https://github.com/boytegar/packboy-builder/pull/311))
- Redesign queued-message interaction ([@yanmxa](https://github.com/yanmxa) in [#313](https://github.com/boytegar/packboy-builder/pull/313))
- Add session naming features ([@hchenxa](https://github.com/hchenxa) in [3438c2c](https://github.com/boytegar/packboy-builder/commit/3438c2c6))

### Changed
- Add contributor ladder documentation ([@yanmxa](https://github.com/yanmxa) in [#301](https://github.com/boytegar/packboy-builder/pull/301))

### Fixed
- Fix agent timeout issue ([@hchenxa](https://github.com/hchenxa) in [66102d0](https://github.com/boytegar/packboy-builder/commit/66102d0b))
- Fix installation issues when rate limited ([@hchenxa](https://github.com/hchenxa) in [1c879ae](https://github.com/boytegar/packboy-builder/commit/1c879ae8))

## [v1.21.4] - 2026-07-11

### Added
- Discover OpenAI model reasoning capabilities dynamically ([@yanmxa](https://github.com/yanmxa) in [f67f5ba](https://github.com/boytegar/packboy-builder/commit/f67f5bac15b47251031457021d6f4fe435c6df34))
- Show model descriptions in the provider picker ([@yanmxa](https://github.com/yanmxa) in [5e7d6b5](https://github.com/boytegar/packboy-builder/commit/5e7d6b5612000493d3c3a5d8404fe8431d402836))

### Changed
- Resolve OpenAI reasoning capabilities live and simplify capability and authentication handling ([@yanmxa](https://github.com/yanmxa) in [0f6af4e](https://github.com/boytegar/packboy-builder/commit/0f6af4ef825eb37372b004ef55c5fb2a5ad56a97))

## [v1.21.3] - 2026-07-10

### Added
- Guard Autopilot LLM steers with an immutable control-plane policy ([@yanmxa](https://github.com/yanmxa) in [26fc698](https://github.com/boytegar/packboy-builder/commit/26fc698a5c1c310c95a0a79523687b8b119df2cb))

### Fixed
- Handle paste in the Autopilot overlay ([@yanmxa](https://github.com/yanmxa) in [160d772](https://github.com/boytegar/packboy-builder/commit/160d772424f77cb0234402b9bae87119782c852c))
- Hold committed scrollback blocks visible across the print handoff ([@yanmxa](https://github.com/yanmxa) in [e02ed42](https://github.com/boytegar/packboy-builder/commit/e02ed422d64c76c634cba4463049feefde99a9f4))

## [v1.21.2] - 2026-07-10

### Fixed
- Keep Autopilot system prompts session-scoped, preserve mission-only saves without rebuilding the reviewer, and refresh the Autopilot panel layout on terminal resize ([@yanmxa](https://github.com/yanmxa) in [339df84](https://github.com/boytegar/packboy-builder/commit/339df8481d5c6ae3885c3d2a026ea7d47c591c96))
- Align the Autopilot continuation marker with tool-result trailers ([@yanmxa](https://github.com/yanmxa) in [d8bb6f6](https://github.com/boytegar/packboy-builder/commit/d8bb6f64))
- Hide redundant successful Edit result summaries while keeping errors visible ([@yanmxa](https://github.com/yanmxa) in [787950b](https://github.com/boytegar/packboy-builder/commit/787950bb))
- Thread Autopilot mission context into permission and bash prompt reviewers ([@yanmxa](https://github.com/yanmxa) in [2eb87bb](https://github.com/boytegar/packboy-builder/commit/2eb87bb2))

## [v1.21.1] - 2026-07-10

### Changed
- Replace legacy PR workflows with the GitHub Apps flow ([@hchenxa](https://github.com/hchenxa) in [#291](https://github.com/boytegar/packboy-builder/pull/291))
- Make the Autopilot mission dialog a direct editor with paste-friendly save, clear, and refine controls ([@yanmxa](https://github.com/yanmxa) in [#292](https://github.com/boytegar/packboy-builder/pull/292))

## [v1.21.0] - 2026-07-09

### Added
- Add configurable Autopilot copilot settings, panel, and lifecycle steers ([@yanmxa](https://github.com/yanmxa) in [#286](https://github.com/boytegar/packboy-builder/pull/286))
- Add Autopilot follow-ups with Suggest steer, hands-free start, and mission lifecycle ([@yanmxa](https://github.com/yanmxa) in [#287](https://github.com/boytegar/packboy-builder/pull/287))

### Changed
- Improve Autopilot start flow and interactive bash handling ([@yanmxa](https://github.com/yanmxa) in [a320e52](https://github.com/boytegar/packboy-builder/commit/a320e52c))

## [v1.20.11] - 2026-07-05

### Added
- Add comments in PRs when title lint fails ([@hchenxa](https://github.com/hchenxa) in [#281](https://github.com/boytegar/packboy-builder/pull/281))

### Fixed
- Fix the chat window height ([@hchenxa](https://github.com/hchenxa) in [#283](https://github.com/boytegar/packboy-builder/pull/283))
- Fix TUI display correctness across streaming, wrapping, and resume ([@yanmxa](https://github.com/yanmxa) in [#279](https://github.com/boytegar/packboy-builder/pull/279))
- Order the tasks list by ID ([@hchenxa](https://github.com/hchenxa) in [#282](https://github.com/boytegar/packboy-builder/pull/282))
- Correct the QA skill working path ([@hchenxa](https://github.com/hchenxa) in [#280](https://github.com/boytegar/packboy-builder/pull/280))

## [v1.20.10] - 2026-07-05

### Added
- Auto-review permission mode ([@yanmxa](https://github.com/yanmxa) in [#270](https://github.com/boytegar/packboy-builder/pull/270))
- Auto-review activity in the UI ([@yanmxa](https://github.com/yanmxa) in [#274](https://github.com/boytegar/packboy-builder/pull/274))

### Changed
- Clarify codebase structure boundaries ([@yanmxa](https://github.com/yanmxa) in [#272](https://github.com/boytegar/packboy-builder/pull/272))
- Render streaming markdown blocks off the UI goroutine ([@yanmxa](https://github.com/yanmxa) in [#275](https://github.com/boytegar/packboy-builder/pull/275))
- Shorten the auto-review reason and scope per-frame result precompute ([@yanmxa](https://github.com/yanmxa) in [#276](https://github.com/boytegar/packboy-builder/pull/276))
- Present the review mode to users as "Autopilot" and relax the judge ([@yanmxa](https://github.com/yanmxa) in [#277](https://github.com/boytegar/packboy-builder/pull/277))

### Fixed
- Stop status-bar context limit flickering between provider windows ([@yanmxa](https://github.com/yanmxa) in [#271](https://github.com/boytegar/packboy-builder/pull/271))

## [v1.20.9] - 2026-07-03

### Added
- ChatGPT subscription OAuth authentication for the OpenAI provider ([@yanmxa](https://github.com/yanmxa) in [#268](https://github.com/boytegar/packboy-builder/pull/268))

## [v1.20.8] - 2026-07-03

### Added
- Binary self-update and upgrade support ([@hchenxa](https://github.com/hchenxa) in [#263](https://github.com/boytegar/packboy-builder/pull/263))

### Fixed
- Keep interactive commands from hanging the TUI ([@yanmxa](https://github.com/yanmxa) in [#264](https://github.com/boytegar/packboy-builder/pull/264))

## [v1.20.7] - 2026-06-27

### Added
- Chinese website translation ([@hchenxa](https://github.com/hchenxa) in [#251](https://github.com/boytegar/packboy-builder/pull/251))

### Changed
- Refresh the README hero and consolidate intro copy ([@yanmxa](https://github.com/yanmxa) in [0274432](https://github.com/boytegar/packboy-builder/commit/0274432e))
- Collapse the features overview image in README ([@yanmxa](https://github.com/yanmxa) in [041f730](https://github.com/boytegar/packboy-builder/commit/041f730b))
- Fold the overview diagram under the open-architecture heading ([@yanmxa](https://github.com/yanmxa) in [5e9de7c](https://github.com/boytegar/packboy-builder/commit/5e9de7c7))
- Drop the arrow in the overview-diagram summary ([@yanmxa](https://github.com/yanmxa) in [e4d971f](https://github.com/boytegar/packboy-builder/commit/e4d971ff))

### Fixed
- Startup banner now visible from launch and tracks the selected model ([@yanmxa](https://github.com/yanmxa) in [3cb94e7](https://github.com/boytegar/packboy-builder/commit/3cb94e7e))
- Defer the startup banner until a model is selected ([@yanmxa](https://github.com/yanmxa) in [be08db9](https://github.com/boytegar/packboy-builder/commit/be08db9d))
- Hide the ctrl+o hint on frozen tool output ([@yanmxa](https://github.com/yanmxa) in [99914a3](https://github.com/boytegar/packboy-builder/commit/99914a37))
- Stop re-rendering committed scrollback history ([@yanmxa](https://github.com/yanmxa) in [1b1ddb1](https://github.com/boytegar/packboy-builder/commit/1b1ddb19))

## [v1.20.6] - 2026-06-18

### Added
- Subagent model overrides route across providers ([@yanmxa](https://github.com/yanmxa) in [#237](https://github.com/boytegar/packboy-builder/pull/237))
- Z.ai GLM Coding Plan provider endpoint ([@wangke19](https://github.com/wangke19) in [#239](https://github.com/boytegar/packboy-builder/pull/239))
- Agnes-AI provider ([@wangke19](https://github.com/wangke19) in [#236](https://github.com/boytegar/packboy-builder/pull/236))

### Changed
- Add provider writing guide ([@onyx679](https://github.com/onyx679) in [#240](https://github.com/boytegar/packboy-builder/pull/240))
- Document cross-provider model routing in the subagent guide ([@yanmxa](https://github.com/yanmxa) in [#237](https://github.com/boytegar/packboy-builder/pull/237))
- Document `make ci` in contributing guide ([@onyx679](https://github.com/onyx679) in [#238](https://github.com/boytegar/packboy-builder/pull/238))
- Guard release skill against running off main ([@yanmxa](https://github.com/yanmxa) in [#244](https://github.com/boytegar/packboy-builder/pull/244))
- Add Product Hunt launch kit ([@yanmxa](https://github.com/yanmxa) in [88ccfbd](https://github.com/boytegar/packboy-builder/commit/88ccfbd7))

### Fixed
- Resolve context window by model ID across all caches ([@yanmxa](https://github.com/yanmxa) in [#243](https://github.com/boytegar/packboy-builder/pull/243))
- Gate vendor/model routing on registered providers ([@yanmxa](https://github.com/yanmxa) in [#237](https://github.com/boytegar/packboy-builder/pull/237))
- Use ApplyPersonaOverlay and guard model override in `-p --persona` ([@dangpeng](https://github.com/dangpeng) in [#231](https://github.com/boytegar/packboy-builder/pull/231))
- Make `--persona` take effect in `-p` print mode ([@dangpeng](https://github.com/dangpeng) in [#231](https://github.com/boytegar/packboy-builder/pull/231))

## [v1.20.5] - 2026-06-16

### Fixed
- Split cached prompt tokens from fresh input for OpenAI-compatible providers, so per-turn input usage no longer multi-counts the re-read cache and cost applies the cache-read rate ([@yanmxa](https://github.com/yanmxa) in [#234](https://github.com/boytegar/packboy-builder/pull/234))

## [v1.20.4] - 2026-06-16

### Fixed
- Truncate by display width so CJK rows don't overflow ([@yanmxa](https://github.com/yanmxa) in [6685385](https://github.com/boytegar/packboy-builder/commit/66853859))
- Stop ToolToggleMsg from leaking into sub-model routing ([@yanmxa](https://github.com/yanmxa) in [9aaf344](https://github.com/boytegar/packboy-builder/commit/9aaf3448))
- Enable Ctrl+V paste to API key input ([@dangpeng](https://github.com/dangpeng) in [edbe190](https://github.com/boytegar/packboy-builder/commit/edbe1907))
- Count cached system prompt in context usage ([@yanmxa](https://github.com/yanmxa) in [3804db8](https://github.com/boytegar/packboy-builder/commit/3804db85))
- Keep conversation cost across compaction ([@yanmxa](https://github.com/yanmxa) in [07bdce3](https://github.com/boytegar/packboy-builder/commit/07bdce37))
- Clear native scrollback on /clear ([@yanmxa](https://github.com/yanmxa) in [2b94daa](https://github.com/boytegar/packboy-builder/commit/2b94daa9))
- Exclude system-reminder blocks from resumed display text ([@yanmxa](https://github.com/yanmxa) in [7790790](https://github.com/boytegar/packboy-builder/commit/77907907))
- Stop reprinting the brand banner on model switch ([@yanmxa](https://github.com/yanmxa) in [dfe0b71](https://github.com/boytegar/packboy-builder/commit/dfe0b71c))
- Always treat typed keys as search in list selectors ([@yanmxa](https://github.com/yanmxa) in [e6cca10](https://github.com/boytegar/packboy-builder/commit/e6cca107))
- Hold images back from text-only models instead of erroring ([@yanmxa](https://github.com/yanmxa) in [75fbe58](https://github.com/boytegar/packboy-builder/commit/75fbe581))

## [v1.20.3] - 2026-06-15

### Fixed
- Sanitize plugin MCP server names to avoid invalid LLM tool names ([@yanmxa](https://github.com/yanmxa) in [822c400](https://github.com/boytegar/packboy-builder/commit/822c4008))
- Deduplicate installed plugin entries, inline action status, fix list layout ([@yanmxa](https://github.com/yanmxa) in [2d21022](https://github.com/boytegar/packboy-builder/commit/2d210229))
- Forward MCP server stderr to the log instead of the terminal ([@yanmxa](https://github.com/yanmxa) in [ea8fc5e](https://github.com/boytegar/packboy-builder/commit/ea8fc5e1))
- Don't re-sync marketplace on plugin install; keep spinner inline ([@yanmxa](https://github.com/yanmxa) in [c4dafc3](https://github.com/boytegar/packboy-builder/commit/c4dafc34))
- Source plugin skills from the enabled-plugin registry instead of all loaded plugins ([@yanmxa](https://github.com/yanmxa) in [#213](https://github.com/boytegar/packboy-builder/pull/213))

## [v1.20.2] - 2026-06-13

### Added
- Persona system: switchable bundles of custom prompt parts (identity/behavior/rules), bundled skills, settings overlay, and a subagent allow-list. `/persona <name>` switches directly; bare `/persona` opens an interactive picker (Enter to switch, Ctrl+O to open files, Ctrl+D to delete). `/identity` is now a `/persona` alias. ([@yanmxa](https://github.com/yanmxa) in [f4947cf](https://github.com/boytegar/packboy-builder/commit/f4947cf), [9ff746f](https://github.com/boytegar/packboy-builder/commit/9ff746f), [317c9fd](https://github.com/boytegar/packboy-builder/commit/317c9fd), [5f0cf63](https://github.com/boytegar/packboy-builder/commit/5f0cf63), [33ebb6f](https://github.com/boytegar/packboy-builder/commit/33ebb6f), [cc2fa45](https://github.com/boytegar/packboy-builder/commit/cc2fa45), [befb2fa](https://github.com/boytegar/packboy-builder/commit/befb2fa), [ef9b407](https://github.com/boytegar/packboy-builder/commit/ef9b407), [ac90b90](https://github.com/boytegar/packboy-builder/commit/ac90b90), [f262ed3](https://github.com/boytegar/packboy-builder/commit/f262ed3)))
- PreToolUse hook: run hooks in the main-session tool path before permission checks and execution ([@zhfeng](https://github.com/zhfeng) in [cdaee75](https://github.com/boytegar/packboy-builder/commit/cdaee75))

### Changed
- Split monolithic `on_provider.go` into convention-named siblings by concern (select, credentials, connect, nav, data, types) ([@yanmxa](https://github.com/yanmxa) in [9e239ca](https://github.com/boytegar/packboy-builder/commit/9e239ca))
- Merge prompt template files to mirror the four system-prompt parts ([@yanmxa](https://github.com/yanmxa) in [a2cbaec](https://github.com/boytegar/packboy-builder/commit/a2cbaec))
- Tune system-prompt content: align security stance, deduplicate reversibility rules, rename "Behavior" to "Honesty" ([@yanmxa](https://github.com/yanmxa) in [4be9d29](https://github.com/boytegar/packboy-builder/commit/4be9d29))
- Drop legacy identity back-compat and remove dead identity selector / `internal/identity` package ([@yanmxa](https://github.com/yanmxa) in [029e021](https://github.com/boytegar/packboy-builder/commit/029e021), [6bbdc21](https://github.com/boytegar/packboy-builder/commit/6bbdc21))
- Split installation instructions by platform in README and site ([@yanmxa](https://github.com/yanmxa) in [80a452f](https://github.com/boytegar/packboy-builder/commit/80a452f))
- Move persona design note from active notes into `docs/concepts` ([@yanmxa](https://github.com/yanmxa) in [0901aa9](https://github.com/boytegar/packboy-builder/commit/0901aa9))

### Fixed
- PreToolUse permission edge cases: skip decider when hook forces a prompt, let "ask" reach the user, consistent "blocked:" error prefix ([@yanmxa](https://github.com/yanmxa) in [c73525e](https://github.com/boytegar/packboy-builder/commit/c73525e))
- `make install` replaces the binary via a fresh inode to fix macOS AMFI code-signature cache rejection ([@yanmxa](https://github.com/yanmxa) in [6bf0277](https://github.com/boytegar/packboy-builder/commit/6bf0277))
- Persona switch persists at the correct scope when a project-pinned persona is active ([@yanmxa](https://github.com/yanmxa) in [99473ab](https://github.com/boytegar/packboy-builder/commit/99473ab))

## [v1.20.1] - 2026-06-11

### Added
- Volcengine Ark LLM provider ([@zhfeng](https://github.com/zhfeng) in [#178](https://github.com/boytegar/packboy-builder/pull/178))
- Windows PowerShell installer and zip release artifacts ([@yanmxa](https://github.com/yanmxa) in [#159](https://github.com/boytegar/packboy-builder/pull/159))
- Appearance panel to switch color theme in TUI ([@yanmxa](https://github.com/yanmxa) in [#149](https://github.com/boytegar/packboy-builder/pull/149))
- Ctrl+D to remove API key with confirmation ([@zhfeng](https://github.com/zhfeng) in [#158](https://github.com/boytegar/packboy-builder/pull/158))
- Ctrl+E to edit API key in place ([@laisongls](https://github.com/laisongls) in [#154](https://github.com/boytegar/packboy-builder/pull/154))
- Windows builds in release artifacts ([@zhfeng](https://github.com/zhfeng) in [#148](https://github.com/boytegar/packboy-builder/pull/148))
- Persona system design documentation ([@yanmxa](https://github.com/yanmxa) in [#144](https://github.com/boytegar/packboy-builder/pull/144))

### Changed
- Simplify system prompt to four-part structure ([@yanmxa](https://github.com/yanmxa) in [#171](https://github.com/boytegar/packboy-builder/pull/171))
- Derive provider list from LLM registry instead of embedded catalog ([@zhfeng](https://github.com/zhfeng) in [#151](https://github.com/boytegar/packboy-builder/pull/151))
- Unify and deduplicate message, agent, and tool types across the codebase ([@yanmxa](https://github.com/yanmxa) in [#132](https://github.com/boytegar/packboy-builder/pull/132), [#138](https://github.com/boytegar/packboy-builder/pull/138), [#139](https://github.com/boytegar/packboy-builder/pull/139), [#141](https://github.com/boytegar/packboy-builder/pull/141))
- Remove dead fields: `Config.Color`, `Message.Meta`, `HookInput.IsInterrupt`, `SessionPermissions.IsBypassAvailable` ([@yanmxa](https://github.com/yanmxa) in [#140](https://github.com/boytegar/packboy-builder/pull/140), [#137](https://github.com/boytegar/packboy-builder/pull/137), [#146](https://github.com/boytegar/packboy-builder/pull/146), [#142](https://github.com/boytegar/packboy-builder/pull/142))
- Unify token-usage naming; report agent input/output separately ([@yanmxa](https://github.com/yanmxa) in [#136](https://github.com/boytegar/packboy-builder/pull/136))
- Rename compaction `Focus` to `SummaryFocus` ([@yanmxa](https://github.com/yanmxa) in [#143](https://github.com/boytegar/packboy-builder/pull/143))
- Drop `Message.From`, pass agent ID to `MessageEvent` explicitly ([@yanmxa](https://github.com/yanmxa) in [#147](https://github.com/boytegar/packboy-builder/pull/147))
- Update provider documentation ([@wangke19](https://github.com/wangke19) in [#174](https://github.com/boytegar/packboy-builder/pull/174))

### Fixed
- Sync install.ps1 logic with install.sh ([@lonicerae](https://github.com/lonicerae) in [cd8f81d](https://github.com/boytegar/packboy-builder/commit/cd8f81d))
- Install script hardening ([@lonicerae](https://github.com/lonicerae) in [#162](https://github.com/boytegar/packboy-builder/pull/162))
- Clear runtime model/provider state on credential removal ([@skeeey](https://github.com/skeeey) in [#161](https://github.com/boytegar/packboy-builder/pull/161))
- Persist OLLAMA_BASE_URL across sessions ([@lonicerae](https://github.com/lonicerae) in [#122](https://github.com/boytegar/packboy-builder/pull/122))
- Add Mimo provider to UI list and resolve base URL from secrets ([@zhfeng](https://github.com/zhfeng) in [#150](https://github.com/boytegar/packboy-builder/pull/150))
- Update welcome header model name on model switch ([@zhfeng](https://github.com/zhfeng) in [#153](https://github.com/boytegar/packboy-builder/pull/153))
- Skip pages deploy workflow in forked repos ([@zhfeng](https://github.com/zhfeng) in [#145](https://github.com/boytegar/packboy-builder/pull/145))
- Fix flaky concurrency-cap retry test hang ([@yanmxa](https://github.com/yanmxa) in [#135](https://github.com/boytegar/packboy-builder/pull/135))

## [v1.20.0] - 2026-06-06

### Added
- Xiaomi MiMo LLM provider ([@zhfeng](https://github.com/zhfeng) in [#106](https://github.com/boytegar/packboy-builder/pull/106))
- SenseNova (商汤日日新) LLM provider ([@wangke19](https://github.com/wangke19) in [#115](https://github.com/boytegar/packboy-builder/pull/115))
- Ollama as LLM provider ([@zhiweiyin](https://github.com/zhiweiyin) in [#90](https://github.com/boytegar/packboy-builder/pull/90))
- Blank model selection via blank input in TUI ([@hchenxa](https://github.com/hchenxa) in [#85](https://github.com/boytegar/packboy-builder/pull/85))
- Inspector user guide in English and Chinese ([@ldpliu](https://github.com/ldpliu) in [#86](https://github.com/boytegar/packboy-builder/pull/86))
- WeChat 公众号 and Slack QR codes in the community section ([@yanmxa](https://github.com/yanmxa) in [#104](https://github.com/boytegar/packboy-builder/pull/104))

### Changed
- **Breaking:** Rename project from gen-code/gen to pcb (三) ([@yanmxa](https://github.com/yanmxa) in [#96](https://github.com/boytegar/packboy-builder/pull/96))
- Website: reposition as a unified agent runtime; editorial-terminal landing fused with the animated intro ([@yanmxa](https://github.com/yanmxa) in [#93](https://github.com/boytegar/packboy-builder/pull/93), [#100](https://github.com/boytegar/packboy-builder/pull/100))
- Rename the in-turn loop counter to "steps", reserve "turn" for the Think→Act cycle ([@yanmxa](https://github.com/yanmxa) in [#94](https://github.com/boytegar/packboy-builder/pull/94))
- Merge LLM ClientFactory + Setup into a single Conn handle ([@yanmxa](https://github.com/yanmxa) in [#116](https://github.com/boytegar/packboy-builder/pull/116))
- Move plugin install + marketplace-sync orchestration into internal/plugin ([@yanmxa](https://github.com/yanmxa) in [#125](https://github.com/boytegar/packboy-builder/pull/125))
- Unify selector list-filter method to updateFilter ([@yanmxa](https://github.com/yanmxa) in [#124](https://github.com/boytegar/packboy-builder/pull/124))
- Display timestamps in a more readable format ([@lonicerae](https://github.com/lonicerae) in [#117](https://github.com/boytegar/packboy-builder/pull/117))
- Report test coverage to Codecov; add Go Report Card and Codecov badges ([@yanmxa](https://github.com/yanmxa) in [#128](https://github.com/boytegar/packboy-builder/pull/128))
- Harden CI: PR commands, title lint, stale bot, and dependabot ([@ldpliu](https://github.com/ldpliu) in [#103](https://github.com/boytegar/packboy-builder/pull/103))

### Fixed
- Banner shows model display name, status bar shows model ID ([@yanmxa](https://github.com/yanmxa) in [#101](https://github.com/boytegar/packboy-builder/pull/101))
- Persist provider base URLs and Vertex region/project across sessions ([@yanmxa](https://github.com/yanmxa) in [#107](https://github.com/boytegar/packboy-builder/pull/107))
- Disable cgo for static builds to support older glibc ([@yanmxa](https://github.com/yanmxa) in [#109](https://github.com/boytegar/packboy-builder/pull/109))
- Clean up gen-code/gen legacy references in code, docs, and assets ([@yanmxa](https://github.com/yanmxa) in [#97](https://github.com/boytegar/packboy-builder/pull/97))
- Drop gen backward compatibility, finish rebrand touches ([@yanmxa](https://github.com/yanmxa) in [#98](https://github.com/boytegar/packboy-builder/pull/98))

## [v1.19.3] - 2026-06-03

### Added
- Scroll command suggestions in TUI ([@hchenxa](https://github.com/hchenxa) in [9dbb55a](https://github.com/boytegar/packboy-builder/commit/9dbb55a))
- Quit/exit commands ([@hchenxa](https://github.com/hchenxa) in [#83](https://github.com/boytegar/packboy-builder/pull/83))
- OWNERS file ([@hchenxa](https://github.com/hchenxa) in [9dbb55a](https://github.com/boytegar/packboy-builder/commit/9dbb55a))

## [v1.19.2] - 2026-06-02

### Added
- Self-learning system: L1 background reviewer, project-partitioned memory store, skill_manage tool, action permission system, and runtime UI with braille progress spinner
- /config Self-Learning panel with extensible layout, scope/value controls, and persistence
- Skip `<system-reminder>` blocks during compaction and re-attach them after
- Inspector: expandable active message chain rows
- Landing page with GitHub Pages deploy, Getting Started page, and Chinese README

### Changed
- Rename compaction `BoundaryID` to `SummaryMessageID` across transcript and compact packages
- Rename provider `IsBusy`→`IsConnecting` and spinner tick→`ProviderConnectingMsg`
- Rename reminder helpers for clarity (`RefreshSystemReminders`→`RequeueSystemReminders`, etc.)
- Tighten system-reminders guideline to two bullets
- Simplify `waitForInput` with an `ingestBatch` helper
- Self-learn refactors: invert permission polarity to deny-encoded defaults, structured recap from action log, dead export cleanup

### Fixed
- Self-learn: config persistence, lifecycle hardening, CI layer violations, security and correctness fixes
- Compaction: use ≡ icon, show summary as system notice (not user turn), drop completed SESSION SUMMARY box, unify manual /compact in place, record summary + boundary in transcript, robust reminder stripping
- Provider: single-flight connect/refresh, drop dead style branch, tidy list layout with animated refresh status
- Windows: handle drive letter and backslash in session path encoding; make build compile by isolating Unix-only syscalls; handle-based kill with group-aware shutdowns
- Drop unused `path/filepath` import in session package

## [v1.19.1] - 2026-05-23

### Fixed
- Broaden @-file recall, cache scans, and smooth viewport in suggest

## [v1.19.0] - 2026-05-23

### Added
- Welcome splash screen with ❭ input prompt glyph
- "auto" theme to match terminal appearance automatically (zhujian)
- Persist thinking effort per model across launches
- Concept documentation: data-flow (en + zh), rendering (en + zh)

### Changed
- Rotate the thinking spinner and agent task indicator instead of flickering
- Cancel/interrupt flow: quiescence handshake, pending latch, defensive fixes across agent/llm/conv layers
- Refactor app model: split model.go (1103 lines) and update.go (821 lines)
- Collapse submit-path indirection; centralize agent submission into SubmitToAgent
- Drop Service interfaces across 7 packages; use concrete types (session, subagent, skill, plugin, mcp, hook)
- Rename Command* → SlashCommand*, overlay → popup, Pairs → InlinedResults, for clarity
- Restructure docs into goal-axis taxonomy with per-package contracts

### Fixed
- Drop thinking-only assistant messages before sending to LLM
- /agent and /skills tab switching skips empty tabs despite help hint (zhujian)
- Preserve old agent IDs across ResyncMessages reconciliation
- Skip interrupt marker in ExtractLastUserText
- Wake Update loop on background hub events
- Remove dead autoTheme variable from theme init (zhujian)

## [v1.18.0] - 2026-05-17

### Added
- Add native DeepSeek provider with updated model catalog and V4 readiness checks (zhujian)
- Add Claude model catalog updates including 1M context support (zhujian)
- Add trace recorder for inference, system, tools, and content provenance (Meng Yan)
- Add web viewer for session tracing and inspection (Meng Yan)

### Changed
- Rename trace concepts to inspector and update related system prompts (Meng Yan)
- Unify record/payload naming and append-only transcript persistence with fsync batching (Meng Yan)
- Refine README feature, usage, configuration, skills, extensions, and open-architecture documentation (Meng Yan)

### Fixed
- Canonicalize `/model` command usage and remove the `/provider` alias (zhujian, Meng Yan)
- Fix stable message IDs, unconditional state patches, and early `session.started` telemetry writes (Meng Yan)
- Escape session IDs in the viewer and deduplicate SSE records across reconnects (Meng Yan)
- Address DeepSeek provider review feedback (zhujian)

## [v1.17.4] - 2026-05-06

### Changed
- Simplify input queue to single-source-of-truth FIFO model, removing SentToInbox/WaitingCount tracking and the "waiting" badge

## [v1.17.3] - 2026-05-06

### Added
- Tavily search provider

### Changed
- Rename BigModel provider display to Z.ai (GLM series)

### Fixed
- Restore Exa search provider after MCP endpoint changes

## [v1.17.2] - 2026-05-06

### Added
- BigModel (Zhipu GLM) LLM provider

### Changed
- Add queue depth metrics and improve queue processing

## [v1.17.1] - 2026-05-05

### Added
- Manual feature documentation for v1.17

### Changed
- Remove dead code and modernize Go patterns

## [v1.17.0] - 2026-05-04

### Added
- Reminder system for proactive context injection during agent execution

### Changed
- Streamlined extensibility documentation in README
- Updated benchmark documentation title
- Updated CHANGELOG with latest changes

## [v1.16.0] - 2026-05-04

### Added
- Open Identity: configurable assistant personas as markdown files at user or project scope; switch with `/identity`. Built-in `identity create` / `identity edit` workflows and auto-generated user-level template.
- Structured system prompt catalog: layered Slot/Section model with hot-patching (`Use` / `Drop` / `Refresh`).
- Reusable panel rendering for input-view selectors.

### Changed
- System prompt assembly refactored around `Section` and `Scope` types; subagent identity is replaced rather than overlaid.
- Documentation reorganized; new `docs/system-prompt.md` consolidates prompt design.

### Removed
- Agent fork mode (`Agent(fork: true)`) — subagents always start with fresh context.
- Legacy prompt template files (`base.txt`, `tools-*.txt`); replaced by `prompts/identity.txt`, `prompts/policy.txt`, `prompts/guidelines/*.txt`.

## [v1.15.14] - 2026-05-02

### Fixed
- Operation mode indicator icon and hint text.

## [v1.15.13] - 2026-05-02

### Removed
- Obsolete permission documentation.

## [v1.15.12] - 2026-05-02

### Added
- Permission system with mode-based access control for agents and tools.
- Subagent matching and routing logic.
- Permission docs (`docs/claude-permission.md`, `docs/pcb-permission.md`).

### Changed
- Subagent executor / loader / registry refactored for type safety.
- Improved bash AST parsing and settings merger.

## [v1.15.11] - 2026-05-01

### Added
- Permission modes for agent execution: `explore`, `edit`, `default`.
- Agent name display logic with generic vs. custom name handling.

### Changed
- Renamed `continueagent` to `continuation`; removed deferred tool.
- Improved progress tracking and queue preview UX.

## [v1.15.10] - 2026-05-01

### Fixed
- Test signatures aligned with updated `renderTask` and queue preview design.

## [v1.15.9] - 2026-05-01

### Added
- Queue methods `DequeuePending` and `RemoveSentToInbox` for precise sent-item lifecycle.
- `HandleAgentMessage` for processing agent-injected user messages.

### Fixed
- Queue input injection: properly remove injected queued items and hold turn boundary until agent confirms.

## [v1.15.8] - 2026-04-30

### Added
- Queue selection: `Up` / `Down` navigate between queue items and history entries.
- OpenAI model token limits fetched from official docs with caching.

### Changed
- Tool execution: parallel only for read-only batches; sequential when side effects are possible.
- Edit tool: clearer error messages when `old_string` is missing or non-unique.
- System prompts: clarify that dependent tool calls must not be batched.
- Queue selected-item styling.

### Fixed
- Release workflow: full git history checkout for CHANGELOG section parsing.

## [v1.15.7] - 2026-04-30

### Changed
- Bind thinking effort to `Ctrl+T`.

### Fixed
- Conversation message handling.

## [v1.15.6] - 2026-04-29

### Fixed
- Min / max item constraints in `AskUserQuestion` schemas.

### Changed
- Release metadata.

## [v1.15.5] - 2026-04-26

### Removed
- Timer model render.

## [v1.15.4] - 2026-04-25

### Added
- MiniMax LLM provider (M2.x family, including Highspeed variants).

### Changed
- README updated with MiniMax provider information.

## [v1.15.3] - 2026-04-25

### Changed
- Refactored Anthropic and OpenAI clients with catalog support.
- Added catalog tests for Anthropic and OpenAI providers.

### Removed
- Thinking-level handling and related model configuration.

### Fixed
- Vertex AI integration for Anthropic models.

## [v1.15.2] - 2026-04-24

### Changed
- CI: use the current changelog section as release notes.
- Build: add `release-push` make target.

### Fixed
- v1.15.1 release notes show only the current version section.

## [v1.15.1] - 2026-04-24

### Fixed
- Hide queue badges and preview entries for items already sent.
- Keep queue selection focused on the last pending item; exit selection when no longer pending.
- Preserve assistant tool-call rendering while tool results are still arriving.
- Summarize repeated tool calls instead of duplicating output.
- Attach `CHANGELOG.md` to GitHub release artifacts.

## [v1.15.0] - 2026-04-24

### Added
- MiniMax provider (initial integration: API key, catalog, client).
- LLM cost tracking via `Money` and `Cost` types.
- Per-message cost tracking in conversations.
- Provider selection and model enrichment.

### Fixed
- API compatibility error handling.
