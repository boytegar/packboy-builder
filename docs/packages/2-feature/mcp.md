---
package: github.com/boytegar/packboy-builder/internal/mcp
layer: feature
---

# mcp

Model Context Protocol (MCP) client — connects to external MCP servers,
lists their tools, and exposes a `Caller` that the tool registry uses to
invoke them. Transport implementations live in `internal/mcp/transport/`.

## Purpose

MCP is how Packboy Builder talks to **external** tool providers (file system
servers, GitHub servers, custom user servers, …). Each configured MCP
server is a separate subprocess (`stdio`) or HTTP endpoint that publishes
a list of tools; this package maintains the connection, surfaces those
tools as `core.ToolSchema` to the agent loop, and dispatches calls
through `Caller`.

Config lives at `<project>/.pcb/mcp.json` (Packboy Builder) or
`<project>/.claude/mcp_servers.json` (Claude-compat).

## Project vs Global Mode & First-Run Initialization

Every project can choose whether to read MCP servers from the project's local config or from the global user config (`~/.pcb/mcp.json`).

### First-Run Initialization
When `pcb` runs in a project where `.pcb/mcp.json` does not yet exist:
1. Creates the `.pcb` directory.
2. If `~/.pcb/mcp.json` exists and defines servers, copies them into `.pcb/mcp.json` with `"mode": "local"`.
3. If no global servers exist, creates `.pcb/mcp.json` with `"mode": "local"` and an empty servers map (`{ "mode": "local", "mcpServers": {} }`).

### Mode Isolation
- **`"mode": "local"` (default)**: Strict isolation. Only servers in `<project>/.pcb/mcp.json` and `<project>/.pcb/mcp.local.json` are loaded. Global user servers are ignored.
- **`"mode": "global"`**: Strict isolation. Only servers in `~/.pcb/mcp.json` are loaded. Local project servers are ignored.

### Switching Mode
- **CLI**: `pcb mcp mode [global|local]` (or `pcb mcp mode` to check current mode).
- **Slash command**: `/mcp mode [global|local]`.
- **TUI Selector**: Press `m` in the `/mcp` list view to instantly toggle between `local` and `global`. The active mode is displayed in the selector header.

## Per-server tool filtering

Every MCP tool schema is re-sent on every request, so a server that
advertises hundreds of tools dominates the context budget — a
143-tool server measured ~53k tokens per turn. `ServerConfig` carries a
per-server filter to cut that at the source:

```json
{
  "mcpServers": {
    "gortex": {
      "command": "gortex",
      "args": ["mcp", "--tools", "nav"],
      "tools": ["explore", "search_symbols", "find_usages"],
      "disabledTools": ["graph_stats"]
    }
  }
}
```

- `tools` — allowlist of **bare** tool names (without the
  `mcp__<server>__` prefix). When non-empty, only those are published
  and callable; everything else the server advertises is dropped before
  the schema is built.
- `disabledTools` — denylist, applied **after** `tools`: a name on both
  lists is dropped. Matching is case-insensitive and trimmed.
- An unconfigured server admits everything, so the filter is opt-in.

`GetToolSchemas` applies the filter when building the schema list, and
`CallTool` re-checks it — a tool hidden from the model is also refused
at the call boundary, so a stale or forged name cannot bypass the
configured surface. Per-server filtering is the coarse cut; the global
`settings.disabledTools` (full `mcp__*` names) is the per-tool
refinement.

## Contract

The package has four natural roles. Two surface as small interfaces;
one uses free functions; one stays on the concrete `*Registry`.

| Role | Shape | Consumers |
|---|---|---|
| **Tools** — tool discovery + execution | `interface{ GetToolSchemas; CallTool }` | agent main loop, slash-command tool selector, subagent executor |
| **Servers** — server listing + connect lifecycle | `interface{ List; Connect; Disconnect; ConnectAll; DisconnectAll; GetConfig }` | `mcp.ConnectServers` (free function), subagent executor |
| **ConfigStore** — load / edit / save server definitions | free functions `PrepareServerEdit` / `ApplyServerEdit` | `pcb mcp edit` CLI subcommand |
| **Manager** — full server-state mutation (add / remove / set-disabled / set-status) | concrete `*Registry` | TUI `/mcp` selector — needs the wide surface and there is exactly one consumer |

`*Registry` satisfies both interfaces; compile-time checks guarantee
this. Consumers narrow by declaration:

```go
var tools   mcp.Tools   = mcp.DefaultRegistry()
var servers mcp.Servers = mcp.DefaultRegistry()
```

```go
package mcp

// Tools — list MCP tool schemas and call one by name. Implemented by *Registry.
type Tools interface {
    GetToolSchemas() []core.ToolSchema
    CallTool(ctx context.Context, fullName string, args map[string]any) (*ToolResult, error)
}

// Servers — manage MCP server connections. Implemented by *Registry.
type Servers interface {
    List() []Server
    Connect(ctx context.Context, name string) error
    Disconnect(name string) error
    ConnectAll(ctx context.Context) []error
    DisconnectAll()
    GetConfig(name string) (ServerConfig, bool)
}

// *Registry is the only implementation; covers the Manager role and
// satisfies both interfaces above.
type Registry struct { /* internal fields */ }

var (
    _ Tools   = (*Registry)(nil)
    _ Servers = (*Registry)(nil)
)

// Free functions.
func NewCaller(tools Tools) *Caller
func PrepareServerEdit(reg *Registry, name string) (*EditInfo, error)
func ApplyServerEdit(reg *Registry, info *EditInfo) error
func ConnectServers(ctx context.Context, servers Servers, serverNames []string) (cleanup func(), errs []error)

// Package-level access.
func Initialize(opts Options) error
func DefaultRegistry() *Registry
func SetDefaultRegistry(reg *Registry)   // test-only
func ResetDefaultRegistry()              // test-only
```

### Why two role interfaces, not one god union

- Consumers that just list/call tools (agent loop, slash-command tool
  selector, subagent) depend on `Tools` — two methods.
- Consumers that browse and connect servers (`ConnectServers`,
  subagent executor) depend on `Servers` — six methods.
- The TUI `/mcp` selector mutates server state (`RemoveServer`,
  `SetDisabled`, `SetConnectError`, …) and takes `*Registry` directly.
  A 10-method interface here would just be `*Registry` renamed —
  TEMPLATE Rule 1 says no.

`*Registry` is the implementation; role interfaces are the public face
that callers narrow to.

## Internals

- `Registry` (`registry.go`) — server name → `Client` map; merges
  user/project/plugin config.
- `Client` (`client.go`) — one per server; owns the transport
  connection, request/response framing, tool list cache.
- `Caller` (`caller.go`) — invokes a tool on the right server based on
  tool name (MCP tool names are namespaced).
- `transport/` — stdio and HTTP transports implementing the MCP
  protocol.
- `config.go` + `edit.go` — load/edit the JSON config files.
- `core_adapter.go` — wraps MCP `tool/call` into `core.Tool` interface.
- `hooks.go` — fires lifecycle hooks (server connect/disconnect).

## Lifecycle

- Construction: `Initialize(Options{CWD, PluginServers})` reads config,
  merges plugin-supplied servers, but does **not** connect.
- Per-connect: `ConnectAll(ctx)` opens transports in parallel; failures
  surface in the returned `[]error`.
- Reload: `/mcp` slash command edits config and reconnects.
- Concurrency: registry is mutex-protected; per-client message routing
  is goroutine-safe.

## Tests

```
internal/mcp/config_test.go               — config parse/merge.
internal/mcp/registry_connecting_test.go  — connect/disconnect cycles.
internal/mcp/hooks_test.go                — lifecycle hook emission.
internal/mcp/tool_filter_test.go          — per-server tools/disabledTools filter (schema + call boundary).
```

## See Also

- Code: `internal/mcp/`, `internal/mcp/transport/`
- Tools: [`packages/tool.md`](tool.md) (MCP tools register here via `core_adapter`)
- Plugins: [`packages/plugin.md`](plugin.md) (plugins can ship MCP servers)
- Reference: [`reference/configuration.md`](../../reference/configuration.md)
- Concepts: [`concepts/extension-model.md`](../../concepts/extension-model.md)
- Layer: `feature`
