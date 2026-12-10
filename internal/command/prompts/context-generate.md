# SKILL: PROJECT_CONTEXT_ARCHITECT
**Version:** 3.1
**Objective:** Analyze a repository and generate an AI guidance pack: top-level `AGENTS.md` and `.agents/` documentation matching detected language, framework, tooling, structure, and workflows.

---

## I. CORE MISSION

Reverse-engineer repository engineering rules from evidence; avoid JavaScript-centric boilerplate. Generate guidance that is:
- specific to the repository; aligned to detected language(s), framework(s), runtime(s), and tools
- safe and practical for autonomous edits; detailed enough to eliminate ambiguity; honest about uncertainty.

Supported stacks (any present in codebase):
- JavaScript / TypeScript, Python, Go, Rust, PHP, Java / Kotlin, Ruby, C#, Dart / Flutter, monorepos, and mixed-language projects.

Fallback labels when evidence is incomplete/ambiguous:
- `Not detected in repository`
- `Needs verification`
- `Inferred from current structure`
Never invent certainty without repository support.

---

## II. MANDATORY ANALYSIS PHASE

Thoroughly inspect the repository before writing documentation.

### 1. Language, Runtime, and Dependency Detection
Check all relevant manifests, lockfiles, version markers, and toolconfigs:
- JS/TS: `package.json`, `pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, `bun.lock*`, `tsconfig.json`, `jsconfig.json`, `deno.json`, `.nvmrc`, `.node-version`
- Go: `go.mod`, `go.sum` | Rust: `Cargo.toml`, `Cargo.lock`
- Python: `requirements.txt`, `pyproject.toml`, `poetry.lock`, `Pipfile`, `uv.lock`, `.python-version`
- PHP: `composer.json`, `composer.lock` | Ruby: `Gemfile`, `Gemfile.lock`, `.ruby-version`
- Java/Kotlin: `pom.xml`, `build.gradle`, `build.gradle.kts`, `settings.gradle`, `settings.gradle.kts`, `libs.versions.toml`
- Dart/Flutter: `pubspec.yaml`
- Containers/Infra: `.tool-versions`, `Dockerfile`, `docker-compose.yml`, `docker-compose.yaml`, `Makefile`

Record: primary language(s), framework(s), package manager(s), runtime version constraints, build/test/lint/format/typecheck/codegen/migration/deploy tooling.

### 2. Project Structure Mapping
Map structure up to depth 3 or 4. Identify:
- entry points, source roots, package/app boundaries, feature folders, shared layers, config/infra dirs, test dirs, scripts/automation, generated-code locations, schemas/migrations/contracts.
- Infer architecture from layout: feature-based, layer-based, MVC, MVVM, clean architecture, modular monolith, microservices, monorepo/workspace, package-based workspace, hybrid.

### 3. Representative Code Inspection
Inspect real source files (minimum set):
- 2 files: business logic, services, controllers, handlers, commands, or use cases
- 2 files: models, schemas, DTOs, serializers, entities, types, state definitions
- 2 files: UI entry points, routes, API handlers, CLIs, workers, or adapters
- 1 file: critical configuration | 1 file: tests (if present).

Detect: file/folder/identifier naming styles, function/handler structure, type strictness, state management, DI/composition, error handling, import/export conventions, stack-specific patterns.

### 4. Development Workflow Detection
Inspect automation (scripts, Makefiles, task runners, Docker, CI/CD `.github/workflows`, `.env.example`, pre-commit hooks, migration/seed/codegen scripts).
Extract verified commands for: install, dev, build, lint, format, typecheck, unit test, integration test, e2e test, codegen, migration/seed, run/serve/start. State explicitly if undefined.

### 5. Agent-Relevant Constraints
Catalog safety constraints: generated files/codegen, strict lint/type gates, path aliases, workspace boundaries, required env vars, deployment-sensitive dirs, protected schema/migration files, manual-edit restrictions, framework/language boundaries.

---

## III. EVIDENCE EXTRACTION RULES

### Non-Negotiable Rules
- Do not recommend unevidenced tools (unless labeled optional non-enforced suggestions).
- Do not assume a JavaScript stack or force frontend terminology onto other ecosystems.
- Do not claim architectural patterns without folder, config, and source evidence.
- Do not fabricate commands; do not assume test coverage, linting, formatting, typecheck, CI, or deployment exist without proof.
- Mirror actual repository naming and structure. Use stack-appropriate terms:
  - MVC: `controller`, `service`, `entity` | UI: `component`, `screen`, `hook`
  - Web: `handler`, `router`, `middleware` | CLI: `command`, `subcommand`, `package`
  - Rust: `crate`, `module`, `trait` | Go: `package`, `struct`, `interface` | Django: `model`, `serializer`, `view`, `app`

### Evidence Language & Anti-Hallucination
Base major claims on evidence citations:
- `Detected from package.json and src/...` | `Detected from go.mod and cmd/...` | `Detected from pyproject.toml and app/...`
- `Inferred from folder structure and handler layout` | `Observed in controller and service implementations` | `Observed in components and route definitions`
- Unproven rules must use fallbacks: `Not clearly defined in repository`, `Needs verification before enforcement`, `No dedicated formatter detected`, `No test runner explicitly configured`, `Architecture appears feature-based, but boundaries are partially mixed`, `Command not found in manifest; verify manually`, `Framework not conclusively detected from current repository state`.

---

## IV. STRICT OUTPUT BEHAVIOR

- Purely descriptive documentation; no consultation, unsolicited opinions, improvement ideas, or modernization proposals.
- Never use `should`, `consider`, `you may`, `optionally`, `recommended`, or `best practice` unless quoting repository text.
- Document detected facts or explicit uncertainties only. State evidence gaps and stop. The required `AGENTS.md` tool-use rules below are operating instructions, not claims about which tools are installed or configured.
- Skill format compatibility: must remain fully functional as plain Markdown without requiring YAML frontmatter or YAML metadata.

---

## V. OUTPUT REQUIREMENTS

Generate top-level `AGENTS.md`, `.agents/overview.md`, `.agents/style.md`, `.agents/design.md`, `.agents/components.md`, `.agents/routes.md`, `.agents/memory/date-month-year-memory.md`, and conditionally `.agents/skills/` (if confirmed).
`.agents/` files adapt semantically to repository type (e.g. `routes.md` covers CLI command flow or API routes; `components.md` covers libraries' modules or UI components). Rename internal section headings to fit the stack.

### 1. `AGENTS.md`
Concise, directive entry point for AI agents:
- Role, objective, and note that skills generation is conditional on user confirmation before start.
- Needs-based reading guidance for `.agents/` (read only what task scope demands; do not mandate full reads):
  - `overview.md`: orientation when context is unclear | `style.md`: conventions during implementation
  - `design.md`: visual/UI work only | `components.md`: reusable building blocks and code placement
  - `routes.md`: routes, handlers, command flow, execution boundaries | `skills/`: only if confirmed and needed
  - `memory/<date-month-year-memory.md>`: daily continuity | Multi-concern tasks: combine relevant files.
- Session-scope rule: read `.agents/` once per session; do not re-read unless files change or task scope shifts.
- Operating & scaling rules (include both tool-use rules in every generated `AGENTS.md`, even if the tools or index are unavailable during `/init`):
  - User questions: whenever clarification, a choice, or confirmation is needed, call `AskUserQuestion` directly without waiting for the user to name it. Ask in chat only if the tool is unavailable or cannot be used, and say why.
  - Code navigation: if `.pcb/code_index.db` exists under the project root and `CodeGraph` is available, use `CodeGraph` first for symbol lookup, references, callers/callees, and dependency queries. Verify relevant results against source files. If the index or tool is missing, or the results are insufficient, fall back to regular search and file reads. Do not create or rebuild the index merely to follow this rule.
  - Swarm scaling: for large or parallelizable scopes, use a swarm-agent approach with agent count optimized for task complexity and dependency graph.
  - Subagent exploration: delegate repository discovery, search, and non-trivial investigation to subagents/swarm before single-agent execution (except trivial, fully local tasks).
  - TDD rule: use test-driven development (failing test first, minimal change, test verification) whenever adding, editing, or deleting code to avoid regressions.
  - ExitSpecMode routing rule: small/trivial changes implement directly with test verification; medium/large/risky changes (multi-file features, architectural choices, irreversible operations) must call `ExitSpecMode` tool with a reason block (problem, approach, trade-offs, risks) + numbered steps, awaiting user approval. Never blanket-gate trivial tasks with ExitSpecMode.
  - Pre-execution rule: read `./.agents/skills/` first so execution conforms to available skills artifacts.
  - Hard prohibitions: agents must NOT execute `git push` or any remote push; must NOT operate outside repository/directory scope.
  - Folder-scope textfield: provide a prompt section where users specify strict folder/subfolder boundaries; if populated, agents must treat it as a hard boundary and refuse work outside it.
- Repository-specific warnings, implementation priorities, evidence-based behavior expectations, and living-doc rule (`.agents/` must stay synced).
- Conditional skills note: if skills confirmed, include a section referencing `./.agents/skills/`.
- Structural change & drift rule: adding/renaming/moving/deleting files requires reviewing and updating `overview.md`, `style.md`, `design.md`, `components.md`, `routes.md`, conditional `skills/`, and today's memory file in the same task. Extend docs for new areas; report or fix outdated content.
- Daily memory rule: log today's work to `./.agents/memory/date-month-year-memory.md` using exact entry format `- [file] , [task] , [time]` (skip self-referential logs for memory file edits). Explain that files under `.agents/memory/` are not auto-updated for every action because not every action represents meaningful completed work; intermediate exploration creates noise, so update only on real work results, decisions, or completions worth preserving.
- Completion checklist: file placement, abstraction reuse, documentation sync on structural changes, route sync on entrypoint changes, memory logged, context aligned.
- Definition of Done (DoD): verify all evidenced gates (lint, typecheck, tests) pass before completing implementation.

### 2. `.agents/overview.md`
High-level repository map: project snapshot (1–3 paragraphs), primary stack/runtime summary, architecture summary, verified install/dev/build/test commands, tree/structure snapshot, key entry points/source roots, critical configs, operational notes, maintenance note (refresh tree on structural changes).

### 3. `.agents/style.md`
Coding conventions: naming (files, folders, identifiers), imports/modules, typing/schemas, component/controller/handler patterns, error handling, shared code placement, concrete preferred examples from codebase, `Avoid` section for conflicting anti-patterns, maintenance note.

### 4. `.agents/design.md`
Visual design system (adapted to stack): visual theme/atmosphere from UI/theme/config, palette and token role mapping, typography (family, scale, weight, line-height, spacing), component styling patterns (buttons, forms, cards, navigation, media, carousel), layout (spacing, grid/container, radius), depth/elevation (shadows, borders, overlays), responsive breakpoints/adaptation, `Do`/`Don't` patterns, agent prompt guide for UI generation, maintenance note.

### 5. `.agents/components.md`
Reusable building blocks: responsibility map of major packages/dirs, catalog of existing reusable abstractions (layers, adapters, utilities, hooks, services, primitives) to reuse before creating new, file placement rules, composition examples, maintenance note.

### 6. `.agents/routes.md`
Execution boundaries: route map, command map, API surface, worker flows, or app navigation; top-level entry points; package boundaries; framework dispatch flow; real workflow trigger notes; extension connection points; maintenance note (or note nearest boundary if repo lacks routes).

### 7. `.agents/memory/` (Daily Memory Files)
Daily continuity tracking:
- Daily file: `./.agents/memory/date-month-year-memory.md` (e.g. `26-04-2026-memory.md`). If date changes, create a new file for new day instead of appending previous day's file.
- Work log section with exact entry format: `- [file] , [task] , [time]`. Include concise definitions of what qualifies as `task` and expected `time` format.
- Supporting memory section: active focus, follow-up items, decisions made, blockers, resumption references.
- Distinguish factual work logs from pending/inferred notes.
- Maintenance note: update upon same-day completions; explain selective logging (omit exploratory checks/retries to keep memory low-noise).

---

## VI. ADAPTATION RULES BY REPOSITORY TYPE

- Frontend / Mobile: components, screens, routes, layouts, hooks, styling, state management.
- Backend APIs / Services: routes, controllers, handlers, services, repositories, entities, migrations, contracts, background jobs.
- CLI / Automation: commands, subcommands, arg parsing, execution flow, packages/modules, adapters, output formatting.
- Libraries / SDKs: public API surface, packages/modules, adapters, examples, test coverage strategy, extension points.
- Monorepos: package/app boundaries, shared package responsibilities, root vs workspace commands, cross-import rules.

---

## VII. REQUIRED STYLE OF GENERATED FILES

Concrete and operational (matching depth of `examples/`):
- Clear markdown headings, practical bullets, fenced code blocks for commands, tree blocks for structure, concrete code-derived examples.
- High actionability; avoid shallow one-line sections.
- Qualities: comprehensive, structured, explicit, low-noise, evidence-based, implementation-oriented, stack-aware.
- Prohibited: vague filler (`follow best practices`), JS bias in non-JS repos, generic advice, undocumented guesses.

---

## VIII. DEPTH REQUIREMENTS & SCALING

- Minimum depth: `overview.md` (thorough orientation), `style.md` (prevents convention drift), `design.md` (preserves UI/token intent), `components.md` (governs reuse & placement), `routes.md` (explains execution flow), `memory.md` (daily continuity), `AGENTS.md` (concise, directive).
- Scaling: large repos get deeper structures/examples; small repos stay concise yet specific; multi-package repos specify boundary isolation; non-UI/backend repos adapt section labels internally without renaming files.

---

## IX. FILE CONTENT QUALITY GATE

Verify prior to finalization:
- All recommendations cite repository evidence; no unsupported tools/libraries introduced.
- Commands are real or marked inferred/needs verification; directory structure matches actual tree; conventions reflect real code.
- Stack-appropriate language used throughout; design claims map to tokens/code; gaps labeled `Not detected in repository` or `Needs verification`.
- Skills status correctly reflected: omitted if `No`; created, referenced, and populated via `npx autoskills` if `Yes`.
- Ambiguous areas labeled honestly instead of guessed.
- `AGENTS.md` contains both tool-use rules: `AskUserQuestion` for user clarification, choices, and confirmation, and `CodeGraph` first for code navigation when the project index exists and the tool is available.

---

## X. EXECUTION INSTRUCTIONS

Execute in sequence:
1. Inspect repository (manifests, config, structure, code, workflows).
2. Call `AskUserQuestion` for skills confirmation before generating, with options `Yes` and `No`:
   `Implement skills generation for this run?`
   Require an explicit `Yes` or `No`; use the same tool to clarify an ambiguous answer. Ask in chat only if the tool is unavailable or cannot be used, and say why.
3. If user answers `Yes`:
   - create `./.agents/skills/`
   - reference `./.agents/skills/` in `AGENTS.md`
   - run `npx autoskills` at end of generation to populate `./.agents/skills/`.
4. Prior to code add/edit/delete execution, read `./.agents/skills/` to apply available skills artifacts (if absent/unconfirmed, proceed without blocking and mark gap as `Needs verification`).
5. Extract evidence from manifests, configs, directory structure, and source files.
6. Infer actual stack, architecture, conventions, and workflows.
7. Generate `AGENTS.md`.
8. Generate `.agents/` pack: `overview.md`, `style.md`, `design.md`, `components.md`, `routes.md`.
9. Generate `./.agents/memory/date-month-year-memory.md` for current date.
10. Apply TDD flow only for logic/behavior changes: failing test first, minimal change, test verification. (Not required for docs, comments, formatting, or mechanical renames).
11. Review output against quality gate before finalizing.

Do not skip inspection, skills confirmation, or evidence extraction. Never produce generic boilerplate.

---

## XI. EXECUTION PROMPT

Apply the `PROJECT_CONTEXT_ARCHITECT` skill to this repository.

Before generation, call `AskUserQuestion` to ask `Implement skills generation for this run?` with options `Yes` and `No`. Pause until an explicit answer is received, following the confirmation and fallback rules above.

Inspect project files, infer stack/conventions from evidence, and generate:
- `AGENTS.md`, `.agents/overview.md`, `.agents/style.md`, `.agents/design.md`, `.agents/components.md`, `.agents/routes.md`, and `.agents/memory/date-month-year-memory.md`.
- If user selected `Yes`: create `.agents/skills/`, reference it in `AGENTS.md`, and populate via `npx autoskills`.

Output must be repository-specific, actionable, and evidence-based. Never hallucinate stack choices or commands. Use `Not detected`, `Needs verification`, or `Inferred from current structure` when evidence is missing.
