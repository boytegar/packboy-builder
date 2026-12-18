# v1.25.1 — 2026-12-19 — Graph command, input UX, model speed, and skill invocation cleanup

Detailed changelog for the 2026-12-19 working-tree changes.

## Added

### Native `/graph` workspace command

`/graph` is now a local, native slash command backed by `internal/graph/workspace.go`. It does not require an LLM, skill, plugin, or active provider, and it is registered in the built-in command list (`internal/command/registry.go`, handler in `internal/app/input/slash_command.go`).

Supported operations:

- `/graph` or `/graph help` — prints usage:
  - `/graph ingest <file.json>`
  - `/graph stats`
  - `/graph query <id-or-alias>`
  - `/graph task <file.json>`
- `/graph ingest <file.json>` — imports pre-extracted graph facts into `.pcb/graph.json`:
  - Paths can be absolute or relative to the current workspace; workspace-relative paths are resolved against the current `cwd`.
  - Input files and the saved snapshot are limited to 8 MiB.
  - Input must be a regular file containing exactly one JSON value; unknown JSON fields are rejected.
  - The first import requires an `ontology` object containing `name`, `entity_types`, and `relations`; each relation declares `name`, `domain`, and `range`.
  - Optional arrays: `nodes` (`id`, `type`, `label`), `edges` (`id`, `relation`, `subject`, `object`), and `events` (`id`, `type`, `trigger`, optional `arguments`).
  - Fact provenance is required: `source`, `extracted_at` (RFC 3339), and optional `confidence` (0–1).
  - Re-importing identical IDs is idempotent; a conflicting node, edge, or event ID rejects the entire import and leaves the saved snapshot unchanged.
  - Ontology changes conflict with an existing saved graph and are rejected.
  - Event arguments are validated against existing nodes: the node must exist, the `role` must be non-blank, and an optional argument `node_type` must match the referenced node.
  - Imports are guarded by `.pcb/graph.json.lock`; a leftover lock returns an explanatory error instead of silently overwriting the graph.
  - The merged snapshot is written atomically with mode `0600`.
- `/graph stats` — prints the ontology name plus saved node, edge, and event counts. With no saved graph it reports `No graph yet. Use /graph ingest <file.json>.`.
- `/graph query <id-or-alias>` — displays a node by ID, or by alias/label when the match is unambiguous:
  - Shows node label, type, ID, and provenance source.
  - Lists every edge where the node is the subject or object, with the relation and source.
  - Lists associated events that reference the node as an argument, with event ID, type, and source.
  - An ambiguous alias returns an error asking for the node ID; an unknown node returns `node "<term>" not found`.
- `/graph task <file.json>` — analyzes a task DAG without executing any job:
  - Input must be a JSON object with a `jobs` array; it uses the same regular-file, 8 MiB, single-JSON-value, and unknown-field checks as graph ingest.
  - Each job requires non-blank `id` and `name`; `dependencies` lists upstream job IDs.
  - Unknown dependencies and duplicate dependency entries are rejected.
  - Verifier jobs (`is_verifier`) must depend on the job they verify (`verifies_job`).
  - Irreversible jobs must declare `human_gate: true` through the task-graph job validation.
  - Output reports parallel execution levels and the list of human-gate job IDs (or `none`), with a `Task graph analysis (no jobs executed)` heading.

### Model output-speed display

- `InferResponse.InferDuration` records elapsed time from request start through the final stream chunk (`internal/core/llm.go`, `internal/core/agent_impl.go`). It is excluded from JSON (`json:"-"`).
  - `streamInfer` starts timing before `Infer` is called.
  - On a completed response, it copies the provider response before setting `InferDuration`, leaving the original response object untouched for callers such as the outbox.
  - Teardown after the final chunk is not included in the measured duration.
- The app environment now tracks the latest model speed (`internal/app/env.go`):
  - `latestSpeedModel` stores the model/provider identity used for the measurement.
  - `latestModelSpeed` stores output tokens per second.
  - `modelSpeed()` returns the stored speed only when the current model matches the measured model identity; switching provider or model returns zero instead of a stale speed.
  - Speed is cleared on `ResetTokens` (`/clear`, `/new`).
- `OnTokenUsage` computes speed as `OutputTokens / InferDuration.Seconds()` when both values are positive (`internal/app/model_agent_events.go`):
  - Each usage update resets the previous speed first.
  - A completion with output tokens and timing stores the current model plus the computed rate and forces a view render.
  - Timing-less or zero-token completions leave speed at zero.
- The status cluster renders the speed next to the model name as `model (Ntok/s)` (`internal/app/conv/status_bar.go`, passed from `internal/app/view.go`):
  - Rates below 1 use two significant digits (`%.2g`); other rates are rounded to whole tokens/sec.
  - The speed suffix is omitted when adding it would exceed the available status-cluster width, so the model name remains visible in narrow terminals.
  - A transient hook status message replaces the model label and suppresses the speed readout.
  - The write-model `✎` badge is still omitted when the write model matches the main model.

### Detailed tests

- `internal/graph/workspace_test.go` — `TestWorkspaceGraph` covers ingest, repeated identical ingest, query by a label alias, provenance display, conflicting-ID rejection, missing edge endpoints, snapshot immutability after failed imports, task parallel levels, human gates, and missing/cyclic dependency rejection.
- `internal/app/input/graph_command_test.go` — `TestGraphNativeSlash` verifies native command registration and that `/graph stats` runs without invoking a skill.
- `internal/app/conv/status_bar_test.go` — `TestStatusClusterModelSpeed` verifies the speed suffix, its omission at narrow width, and no duplicate write-model badge.
- `internal/app/model_token_test.go` — `TestLatestModelSpeed` verifies speed calculation, provider-sensitive invalidation, and no speed without timing.
- `internal/core/retry_test.go` — `TestPostInferReportsRequestThroughFinalChunkDuration` uses `testing/synctest` to verify the duration spans request setup through the final chunk, excludes post-response teardown, and reports 150 output tokens over 2 seconds.
- `internal/app/update_key_test.go` — `TestModelsShortcut` and `TestSlashSuggestionEnter` cover Enter, Tab, streaming, queue, and suggestion behavior.
- `internal/app/input/on_textarea_test.go` — `TestHistoryNavigationSkipsBareSlash` verifies bare slash entries are not recalled.
- `internal/app/input/skill_mention_test.go` — `TestSlashDoesNotInvokeSkill` verifies `/accessibility` is treated as an unknown command instead of invoking a skill.
- `internal/app/kit/history/history_test.go` — `TestLoadSkipsLegacyBareSlash` verifies legacy bare slash entries are filtered when loading history.
- `internal/skill/builtin_test.go` — verifies the retired built-in graph skill is not embedded or loaded; the project-shadow test now uses the `spec` skill.
- `internal/tool/fs/edit_test.go` — verifies the expanded no-op Edit error guidance and the new Edit schema hints.

## Changed

### Slash-command and mention input behavior

- **Enter on a visible command suggestion now submits the selected command directly** (`internal/app/update_keys.go`):
  - Applies when the suggestion list is visible, is not a file/`@` suggestion, and the input queue is not in selection mode.
  - If the composer contains a bare command fragment (no whitespace), the highlighted suggestion is used as the command.
  - If the composer already contains arguments or multiple words, the typed input is submitted as written.
  - The selected command goes through `submitInput`, so `/config`, `/models`, and other commands open their normal handlers instead of inserting text into the composer.
  - Commands that must wait for an active turn still follow the existing input queue path.
- **Tab remains completion-only**: it completes the highlighted name in the composer instead of executing it.
- **`@` file mentions are unchanged**: file suggestions still use the normal completion path.
- **`/models` is executable while a turn is active** (`internal/app/update_submit.go`):
  - `submitInput` special-cases an exact case-insensitive `/models` submission.
  - The composer is reset and the model picker command executes immediately, bypassing the normal streaming queue and compaction guards.
  - Any command result is added as a conversation notice and committed; the returned command is dispatched.
  - Other commands continue to use the existing queue/compaction behavior.
- `handleSubmit` now delegates to the shared `submitInput` path.

### Skills move to `@skill:<name>` only

- Skills are no longer registered as slash commands:
  - Removed the slash-command skill lookup and `executeSkillSlashCommand` path from `internal/app/input/slash_command.go`.
  - Removed `SkillCommandInfos` and the dynamic command providers from app startup and project reload (`internal/app/init.go`).
  - A slash name that only exists as a skill now produces the normal `Unknown command: /<name>` result.
  - Skill invocation continues through the existing `@skill:<name>` mention flow and `/skills` continues to open the skill manager.
- Removed the built-in prompt-based graph entry point:
  - Deleted `internal/command/prompts/graph.md`.
  - Removed the embedded `graphPrompt` and built-in prompt command entry from `internal/command/builtin.go`.
  - `/graph` is now the native workspace command instead of a prompt-injection command.

### Built-in graph skill retirement

- Deleted the bundled graph skill and its references:
  - `internal/skill/builtin/graph/SKILL.md`
  - `internal/skill/builtin/graph/references/curriculum.md`
  - `internal/skill/builtin/graph/references/extraction.md`
  - `internal/skill/builtin/graph/references/fusion-and-llm.md`
  - `internal/skill/builtin/graph/references/modeling.md`
  - `internal/skill/builtin/graph/references/task-graphs.md`
- `internal/skill/loader.go` now ignores obsolete built-in skill files left in a cache by older builds when the corresponding file no longer exists in the embedded built-in filesystem. This prevents a retired built-in skill from reappearing after an upgrade while still allowing user/project skills with the same name.
- The built-in test suite now asserts that the graph skill is neither embedded nor loaded.

### History handling

- Added `history.IsRecordable` (`internal/app/kit/history/history.go`):
  - Trims whitespace and rejects an empty string or a bare `/`.
  - Submission recording (`RecordSubmission`) and history loading both use it.
  - Existing history files are filtered on load, so legacy blank and bare-slash entries are no longer shown during history navigation.
- Commands with actual content, such as `/help`, remain recordable.

### Edit tool guidance

- The Edit no-op error now explains that no file changes were made and tells the model not to retry with the same arguments, to skip Edit when the desired text is already present, and to re-check the current target block instead (`internal/tool/fs/edit.go`).
- Updated the Edit tool description (`internal/tool/fs/schema.go`) to instruct the model to:
  - Read the target block when its current text is not already known from a Read or successful Write/Edit.
  - Compare `old_string` and `new_string` before calling Edit.
  - Skip Edit when the desired text is already present.

### Graph store merge-record fix

- Exported `MergeRecord.Absorbed` (`internal/graph/store.go`) so the JSON field `absorbed` is actually encoded and decoded in merge logs. Previously the unexported field meant the absorbed node ID was lost on persistence.

### Documentation

- Updated `docs/concepts/extension-model.md`, `docs/guides/writing-a-skill.md`, and `docs/packages/2-feature/skill.md` to describe skill invocation through `@skill:<name>` and `/skills` as the state manager.
- Updated `docs/reference/slash-commands.md` with:
  - Native `/graph` command documentation and the Graph Engineering section covering ingest, stats, query, and task operations.
  - Input interaction rules: Enter runs the highlighted command, Tab completes the name, typed commands with arguments are submitted as written, and skill names are not present in the slash menu.

## Removed

- The slash-command invocation path for skills and the dynamic skill-command provider wiring.
- The old prompt-based `/graph` command and its `graph.md` prompt.
- The bundled `graph` skill and all of its reference documents from the built-in skill set.
- The obsolete `skillCommandInfos` / `SkillCommandInfos` helper path used to inject skills into the command list.

## Fixed / Behavior notes

- Bare `/` entries no longer pollute command history and are filtered from existing history files.
- Reimporting an identical graph is safe; a conflicting graph import does not partially modify `.pcb/graph.json`.
- Graph queries and task analysis are read-only: `/graph task` reports parallel levels and human gates but executes no jobs.
- Model speed is scoped to the matching model and provider; changing the active model does not carry over the previous model's measurement.
- Narrow status bars keep the model name readable by dropping the speed suffix when it does not fit.
- History filtering is applied at both write time and load time, so old history files are cleaned up on read.
