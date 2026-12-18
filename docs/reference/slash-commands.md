# Slash Commands

## Overview

Slash commands are typed directly in the TUI input box. They trigger local UI actions or inject structured prompts without sending a regular chat message.

| Command | Function |
|---------|----------|
| `/models` | Select model and manage provider connections |
| `/new` | Start a fresh session (persists and closes the current one) |
| `/clear` | Clear chat history |
| `/fork` | Fork the current conversation into a new session |
| `/resume` | Resume a previous session (opens the session selector) |
| `/name` | Set or change the current session's name |
| `/compact` | Summarize the conversation to reduce context size |
| `/persona` | Switch the active persona (alias: `/identity`) |
| `/tools` | Enable / disable tools |
| `/skills` | Manage skill states (enable / disable / activate) |
| `/agents` | Manage available agents (enable / disable) |
| `/mcp` | Manage MCP servers (add / edit / remove / connect / list) |
| `/plugin` | Manage plugins (list / install / marketplace / enable / disable / info) |
| `/reload-plugins` | Reload plugins and refresh plugin-backed skills, agents, MCP, and hooks |
| `/think` | Set or cycle thinking effort (none / low / medium / high / xhigh) |
| `/tokenlimit` | Set input/output token budgets for the main agent vs. sub-agents (saved to global settings) |
| `/search` | Select the search engine for web search |
| `/config` | Configure appearance and other settings |
| `/init` | Create AGENTS.md (or CLAUDE.md with `--claude`) and rules |
| `/memory` | View and manage memory files (list / show / edit) with `@import` support |
| `/loop` | Schedule recurring or one-shot prompts and manage loop jobs |
| `/goal` | State a goal and let autopilot drive until it's met (`/goal <text>`, `/goal clear`) |
| `/autopilot` | Configure the autopilot copilot (steers, system prompt, mission) |
| `/evolve` | Configure self-learning (skills and memory) |
| `/refine` | Review trajectory and apply evidence-backed updates to harness state (prompts, memories, skills, subagent specs) with rollback support |
| `/yolo` | Toggle bypass permissions — auto-accept all tool calls (`/yolo`, `/yolo on\|off`) |
| `/graph` | Import/query a local knowledge graph or analyze a task DAG (no LLM required) |
| `/help` | Show available commands |
| `/quit` | Exit the application (`/exit` also works) |

`/models`, `/new`, `/clear`, `/fork`, `/resume`, `/name`, `/compact`, `/persona` (`/identity` is a
second registry entry aliasing it), `/tools`, `/skills`, `/agents`, `/mcp`, `/plugin`,
`/reload-plugins`, `/think`, `/tokenlimit`, `/search`, `/config`, `/init`, `/memory`, `/loop`,
`/goal`, `/autopilot`, `/evolve`, `/refine`, `/yolo`, `/help`, and `/quit` are the registry's
built-ins (`internal/command/registry.go`).

`/add` and `/selflearn-demo` have handlers but are intentionally absent from the `/help`
listing. `/add` is the `<file>#<symbol>` context-attachment form.

## Builtin prompt commands

The binary also ships prompt workflows — invoking one expands its markdown body into a
structured instruction instead of running a local UI action. They surface in `/help` under
"Custom Commands", and a same-named command on disk overrides them
(`internal/command/builtin.go`):

| Command | Function |
|---------|----------|
| `/simplify` | Review the changed code with 4 parallel cleanup agents (reuse, simplification, efficiency, altitude), then apply the fixes |
| `/plan` | Plan a feature/change — gather knowledge to ≥90% confidence, ask clarifying questions if below threshold, then write a grounded plan to `notes/active/` |

## Graph Engineering

- `/graph` — show usage; no skill or provider needed.
- `/graph ingest <file.json>` — import pre-extracted facts. First import requires an `ontology` object with `name`, `entity_types`, and `relations`. Each relation declares `name`, `domain`, and `range`. Optional arrays: `nodes` (`id`, `type`, `label`), `edges` (`id`, `relation`, `subject`, `object`), `events` (`id`, `type`, `trigger`, optional `arguments`). Facts need `provenance` with `source`, `extracted_at` (RFC 3339), and optional `confidence` (0–1). Reimporting identical IDs is safe; conflicts reject the entire import. Data stays in `.pcb/graph.json`.
- `/graph stats` — count saved nodes, edges, and events.
- `/graph query <id-or-alias>` — display a node, its direct relations and associated events, with source references. Use an ID if an alias is ambiguous.
- `/graph task <file.json>` — analyze a JSON object with a `jobs` array. Each job needs an `id` and `name`; `dependencies` lists upstream job IDs. Set `human_gate: true` for irreversible jobs. Output shows parallel levels and gate IDs; no job is executed.

Paths can be absolute or relative to the current workspace. Import files and the saved snapshot are limited to 8 MiB. If a crashed import leaves `.pcb/graph.json.lock`, remove that directory only after confirming no import is running.


## Custom commands

Commands under `~/.pcb/commands/`, `.pcb/commands/`, or a plugin's `commands/` directory join
the same list, matched by full name (`namespace:name` when a namespace is set). Priority runs
user → user-plugin → project-plugin → project, with the higher-priority command winning on a
name collision, and any of them overriding a builtin of the same name.

## UI Interactions

- Commands are matched against the registry as the user types; a suggestion dropdown appears.
- **Enter** runs the highlighted command directly; **Tab** only completes its name. A typed command with arguments is submitted as written. Commands that must wait for an active turn still use the input queue.
- Skill names do not appear in the slash menu. Type `@skill:<name>` in a prompt to invoke a skill. `/skills` still opens the skill manager.
- Selector commands (`/models`, `/skills`, `/search`, etc.) open a scrollable picker overlay.
- `/clear` immediately resets the visible conversation.
- `/think` cycles through effort levels (none / low / medium / high / xhigh) and updates the effort badge above the input and the status bar indicator. Use `/think <level>` to set a specific level directly.
- `/loop` has a dedicated reference page: see [Loop Scheduling Command](./loop.md).

## Automated Tests

```bash
go test ./internal/command/... -v
```

Covered — registry and resolution (`internal/command`):

```
TestBuiltinCommandsUseModelsAndExcludeRemovedCommands
                          — /models is registered; /model and /glob are absent
TestGetMatchingCommands_IncludesDynamicProviders
                          — dynamic providers feed the suggestion dropdown
TestGetMatchingCommands_IncludesCustomCommands
                          — disk commands appear alongside builtins
TestLoadCustomCommandFile_WithFrontmatter
TestLoadCustomCommandFile_WithoutFrontmatter
                          — frontmatter is optional; description parsed when present
TestLoadCustomCommandFile_NamespaceInFrontmatter
                          — a namespace produces namespace:name
TestIsCustomCommand_MatchesCustomCommands
TestIsCustomCommand_MatchesUserAndProjectCommands
                          — lookups match both the full name and the bare name
TestLoadCommandsFromDir
TestLoadCommandsFromDir_NonexistentDir
                          — a missing commands/ directory is not an error
TestProjectCommandOverridesUser
TestUserCommandWithoutNamespace
                          — command priority: project overrides user
TestPluginCommandScope   — plugin-provided commands load at the right scope
```

Covered — builtin prompt commands and shadowing (`internal/command`):

```
TestSimplifyShipsAsBuiltinPromptCommand
TestPlanShipsAsBuiltinPromptCommand
                          — the embedded workflows resolve and appear in the listing
TestDiskCommandShadowsBuiltinPromptCommand
                          — a same-named command on disk overrides the builtin
```

Covered — slash handlers (`internal/app/input`, `tests/integration/cli`):

```
TestYoloCommandToggle · TestYoloCommandOnOff · TestYoloCommandUsage
TestYoloCommandLockedOut · TestYoloCommandOffWhenLockedStillEmits
TestGoalCommandStatesTheGoal · TestGoalCommandClears
TestGoalCommandReportsTheCurrentGoal · TestGoalIsKeptInTheTranscript
TestHelpCommand           — `pcb help` exits 0 and lists the commands
TestSessionFork_IsIndependent
                          — /fork yields a session whose history diverges from its parent
```

Cases to add:

```go
func TestSlashClear_ResetsConversation(t *testing.T) {
    // /clear must empty the message history
}

func TestSlashFork_CreatesNewSession(t *testing.T) {
    // /fork must create a new independent session with original history
}

func TestSlashCompact_TriggersCompaction(t *testing.T) {
    // /compact must trigger compaction and return summary
}

func TestSlashThink_CyclesLevels(t *testing.T) {
    // /think must cycle none → low → medium → high → xhigh → none
}

func TestSlashModels_SwitchesModel(t *testing.T) {
    // /models selection must change active model immediately
}

func TestSlashSearch_SwitchesEngine(t *testing.T) {
    // /search selection must change active search engine
}

func TestSlashTokenlimit_ShowsUsage(t *testing.T) {
    // /tokenlimit must show current usage and context limit
}

func TestSlashResume_OpensSessionSelector(t *testing.T) {
    // /resume must open the session selector overlay
}

func TestSlashTools_OpensToolSelector(t *testing.T) {
    // /tools must open the tool enable/disable overlay
}

func TestSlashPlan_InjectsPromptWorkflow(t *testing.T) {
    // /plan must inject the planning prompt body, not a local UI mode
}

func TestSlashSkills_TogglesState(t *testing.T) {
    // /skills must toggle skill state between disable/enable/active
}
```

## Interactive Tests (tmux)

```bash
tmux new-session -d -s t_cmds -x 220 -y 60
tmux send-keys -t t_cmds 'pcb' Enter
sleep 2

# Test 1: /help
tmux send-keys -t t_cmds '/help' Enter
sleep 2
tmux capture-pane -t t_cmds -p
# Expected: all available commands listed

# Test 2: /clear
tmux send-keys -t t_cmds 'hello' Enter
sleep 4
tmux send-keys -t t_cmds '/clear' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: blank conversation view

# Test 3: /think — cycle through levels
tmux send-keys -t t_cmds '/think' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: thinking level options (none / low / medium / high / xhigh)

# Test 4: /models (tabbed picker for models and providers)
tmux send-keys -t t_cmds '/models' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: tabbed picker with Models and Providers tabs

# Test 5: /search
tmux send-keys -t t_cmds Escape
tmux send-keys -t t_cmds '/search' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: search engine selector

# Test 6: /tokenlimit
tmux send-keys -t t_cmds '/tokenlimit' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: token-limit selector (Main agent / Sub-agent / Sub-agent (write))

# Test 7: /init — test in a fresh directory
tmux send-keys -t t_cmds C-c
tmux send-keys -t t_cmds 'mkdir -p /tmp/init_test && cd /tmp/init_test && pcb' Enter
sleep 2
tmux send-keys -t t_cmds '/init' Enter
sleep 3
ls /tmp/init_test/AGENTS.md
# Expected: AGENTS.md created at project root

# Test 8: Command suggestion dropdown
tmux send-keys -t t_cmds C-c
tmux send-keys -t t_cmds 'pcb' Enter
sleep 2
tmux send-keys -t t_cmds '/mod'
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: suggestion dropdown shows /models as match

# Test 9: /fork
tmux send-keys -t t_cmds C-c
sleep 0.3
tmux send-keys -t t_cmds 'hello' Enter
sleep 4
tmux send-keys -t t_cmds '/fork' Enter
sleep 2
tmux capture-pane -t t_cmds -p
# Expected: new session created with original history

# Test 10: /compact
tmux send-keys -t t_cmds '/compact' Enter
sleep 5
tmux capture-pane -t t_cmds -p
# Expected: compaction triggered; summary shown

# Test 11: /skills
tmux send-keys -t t_cmds '/skills' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: skill selector titled "Manage Skills"

# Test 12: /agents
tmux send-keys -t t_cmds '/agents' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: agent selector titled "Manage Agents"

# Test 13: /mcp
tmux send-keys -t t_cmds '/mcp' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: MCP selector titled "MCP Servers"

# Test 14: /plugin
tmux send-keys -t t_cmds '/plugin' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: plugin management panel titled "Plugin Manager"

# Test 15: /memory
tmux send-keys -t t_cmds '/memory' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: loaded memory files displayed

# Test 16: /resume
tmux send-keys -t t_cmds '/resume' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: session picker overlay is shown

# Test 17: /tools
tmux send-keys -t t_cmds '/tools' Enter
sleep 1
tmux capture-pane -t t_cmds -p
# Expected: tool selector titled "Manage Tools"

tmux kill-session -t t_cmds
rm -rf /tmp/init_test
```
