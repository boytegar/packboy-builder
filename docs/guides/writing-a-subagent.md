# Using subagents

PCB ships four roles. The parent must pass an explicit `name` when calling `Agent`.

| Role | Job |
|---|---|
| `explorer` | Find facts and trace code paths. |
| `planner` | Turn a request into bounded implementation steps. |
| `implementer` | Write code and tests within delegated files in swarm mode. |
| `reviewer` | Review a diff and test gaps independently, without editing. |

Only the parent can spawn. `default` and `explore` are read-only. To edit, the parent must be in swarm mode and specify `name: implementer`, `mode: edit`, and `write_paths`. Use explicit workspace-relative files, not globs or directories. New files must have an existing parent directory. Every target of a batch must be delegated. Subagents do not run shell commands or third-party tools; the parent runs tests and builds.

```json
{
  "name": "implementer",
  "mode": "edit",
  "write_paths": ["internal/example/handler.go", "internal/example/handler_test.go"],
  "description": "Handle empty requests",
  "prompt": "Update the handler and add a regression test for empty requests. Report the files changed and what the parent should verify."
}
```

## Migrating older setups

- Replace `researcher` with `explorer`. Replace `worker` with the role that fits; use `reviewer` for independent review and let the parent run tests instead of spawning `tester`.
- Move reusable domain instructions from custom agent files into skills or delegation briefs. External definitions, including files named after built-in roles, are rejected. Remove plugin agent definitions and the `agents` manifest field before loading the plugin again.
- `/persona` keeps its existing `system/*.md` files for parent SOUL text. Keep only optional `description` in persona `settings.json`; remove bundled skills and move runtime settings to ordinary PCB settings. Personas containing legacy agent filters, skill settings, runtime overlays, or bundled skills are rejected.
