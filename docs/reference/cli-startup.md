# CLI Entry & Startup Modes

## Overview

`pcb` supports several startup modes controlled by flags. The TUI is only launched in interactive mode; other modes produce plain stdout output.

| Flag | Behavior |
|------|----------|
| `pcb` | Launch interactive TUI |
| `pcb "message"` | Launch TUI and submit the message on startup |
| `pcb --send "message"` | Launch TUI and submit the message on startup (flag form) |
| `pcb --send -` | Launch TUI and submit piped stdin on startup |
| `pcb -p "prompt"` | Non-interactive: print response to stdout, no TUI |
| `pcb --plan "task"` | Start in plan mode (read-only) |
| `pcb -c` | Resume the most recent session |
| `pcb -r` | Pick a session from a list |
| `pcb -r <id>` | Resume a specific session directly |
| `pcb -c --fork` | Fork the most recent session |
| `pcb -r <id> --fork` | Fork a specific session |
| `pcb --plugin-dir PATH` | Load plugins from a directory |
| `pcb --persona NAME` | Activate a persona on startup |
| `pcb --yolo` | Bypass permissions for this launch only (auto-accept all tool calls) |
| `pcb version` | Print version string |
| `pcb help` | Print help |

## UI Interactions

- **Interactive mode**: full TUI with input box, streaming output, and status bar.
- **Print mode (`-p`)**: no TUI; response is written to stdout line by line.
- **Plan mode**: status bar shows `[PLAN MODE]`; write tools are blocked.
- **Session resume (`-r`)**: a scrollable session picker is shown before the TUI starts.

### Auto-send (`--send`, positional message)

`pcb "message"` and `pcb --send "message"` both launch the TUI and **submit** the
message as soon as it is up — no Enter needed. The positional form is the
everyday shortcut; `--send` is the flag form, for supervisors and scripts that
need a stable flag rather than a positional argument.

The two differ only in how the message is supplied:

| | `pcb "message"` | `pcb --send "message"` |
|---|---|---|
| Input | positional argument | flag value |
| Stdin | not read | `--send -` reads the message from stdin |
| With `-r <id>` | first positional is taken as the session ID | unambiguous — pair freely: `pcb -r <id> --send "msg"` |

Guard rails, all rejected at the CLI with a message naming the conflict:

- `--send` + `-p`/`--print` — print mode has no TUI to submit into.
- `--send` + a positional message — the positional already submits on launch, so both together would submit two turns.
- `--send -` with empty stdin — there is nothing to submit.

A bare `echo "msg" | pcb` does **not** take this path: with no flag, piped stdin
selects print mode (response to stdout, exit). Use `echo "msg" | pcb --send -`
to submit piped input into the TUI instead.

### `--yolo` vs `/yolo`

Both enable the same orthogonal bypass-permissions flag (auto-accept every tool
call), but they differ in two deliberate ways:

| | `/yolo on` (in-TUI) | `--yolo` (launch flag) |
|---|---|---|
| Persists `bypassEnabled` to `~/.pcb/settings.json` | yes | **no** — per-launch only |
| Effect on a locked-out settings file (`allowBypass: false`) | refused, notice shown | refused with a **stderr warning, launch continues** |

`--yolo` is a per-launch override for automation (e.g. a supervisor emitting the
argv), so a plain `pcb` launch afterwards is back to the approving default and a
resume must re-request the flag. It never changes the operation mode — bypass
stays orthogonal, exactly as `/yolo` treats it.

The lockout still wins: with `allowBypass: false`, the flag is ignored and a
one-line warning goes to stderr. A locked-out `--yolo` deliberately does *not*
exit non-zero, because the caller owns the pane and a hard failure would leave
it empty rather than merely un-bypassed.

## Automated Tests

```bash
GOCACHE=/tmp/gocache go test ./tests/integration/cli/... ./tests/integration/session/...
```

Covered:

```
TestVersionCommand                — pcb version prints version string without provider
TestHelpCommand                   — pcb help shows usage text (incl. --send)
TestNonInteractivePrintMode       — -p writes response to stdout, no TUI
TestSendFlagRejectsConflicts      — --send rejects -p, positional message, empty `--send -` stdin
TestSessionFork_IsIndependent     — --fork creates independent session with ParentSessionID
TestSession_ContinueRestoresMessages — -c restores all messages in correct order
TestPlanMode_BlocksWriteTools     — --plan flag: write tools are blocked
TestPlanMode_AllowsReadTools      — --plan flag: read tools work normally
```

Unit coverage for `--yolo` (launch flag → bypass) lives in
`internal/app/yolo_launch_test.go`; it asserts the enable path, the
no-flag-leaves-persisted-state-alone path, the lockout warning, and that the flag
never writes `settings.json`.

```bash
GOCACHE=/tmp/gocache go test ./internal/app/ -run Yolo
```

Unit coverage for `--send`:

- `cmd/pcb/send_test.go` — `resolveSend`: flag value, `-` reads stdin (and trims), empty-stdin error, rejection of `-p` and positional, and that only `-` touches stdin (the pipe-ownership contract).
- `internal/app/send_launch_test.go` — `applyRunOptions` maps `Send` onto the initial-prompt path, and `Send` wins over `Prompt` when a caller bypasses the CLI guard.

```bash
GOCACHE=/tmp/gocache go test ./cmd/pcb/ -run Send
GOCACHE=/tmp/gocache go test ./internal/app/ -run Send
```

## Interactive Tests (tmux)

For transcript-specific startup validation, including `-c`, `-r`, `--fork`, and project transcript layout, see `docs/packages/session.md`.

```bash
tmux new-session -d -s t_cli -x 200 -y 50

# Test 1: Basic TUI startup
tmux send-keys -t t_cli 'pcb' Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: TUI appears with input box and status bar

# Test 2: Non-interactive print mode
tmux send-keys -t t_cli C-c
tmux send-keys -t t_cli 'pcb -p "what is 1+1"' Enter
sleep 5
tmux capture-pane -t t_cli -p
# Expected: "2" on stdout; no TUI launched

# Test 3: Plan mode startup
tmux send-keys -t t_cli 'pcb --plan "analyze this project"' Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: [PLAN MODE] visible in status bar
tmux send-keys -t t_cli C-c

# Test 4: Session resume picker
tmux send-keys -t t_cli 'pcb -r' Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: session list sorted by recency; navigate with arrow keys
tmux send-keys -t t_cli C-c

# Test 5: Continue latest session
tmux send-keys -t t_cli 'pcb -c' Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: latest session opens immediately with prior history
tmux send-keys -t t_cli C-c

# Test 6: Resume specific session by ID
PROJECT_DIR=~/.pcb/projects/$(pwd | sed 's#/#-#g')
SESSION_ID=$(find "${PROJECT_DIR}/transcripts" -name '*.jsonl' | head -1 | xargs basename | sed 's/\.jsonl$//')
tmux send-keys -t t_cli "pcb -r ${SESSION_ID}" Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: specified session loads directly without picker
tmux send-keys -t t_cli C-c

# Test 7: Version command (no provider needed)
tmux send-keys -t t_cli 'pcb version' Enter
sleep 1
tmux capture-pane -t t_cli -p
# Expected: version string printed to stdout

# Test 8: Help command
tmux send-keys -t t_cli 'pcb help' Enter
sleep 1
tmux capture-pane -t t_cli -p
# Expected: usage text with flags and subcommands

# Test 9: Plugin dir flag
mkdir -p /tmp/cli_plugin_test/.pcb-plugin
mkdir -p /tmp/cli_plugin_test/skills/hello
cat > /tmp/cli_plugin_test/.pcb-plugin/plugin.json << 'PEOF'
{"name": "cli-test", "version": "1.0.0", "description": "test"}
PEOF
cat > /tmp/cli_plugin_test/skills/hello/SKILL.md << 'PEOF'
---
name: hello
description: Say hello
allowed-tools: []
---
Say "plugin loaded" and nothing else.
PEOF
tmux send-keys -t t_cli 'pcb --plugin-dir /tmp/cli_plugin_test' Enter
sleep 2
tmux send-keys -t t_cli '/skills' Enter
sleep 1
tmux capture-pane -t t_cli -p
# Expected: "hello" skill listed from plugin
tmux send-keys -t t_cli C-c

# Test 10: Fork latest session
tmux send-keys -t t_cli 'pcb -c --fork' Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: new session with history from latest session

# Test 11: Fork specific session by ID
tmux send-keys -t t_cli C-c
tmux send-keys -t t_cli "pcb -r ${SESSION_ID} --fork" Enter
sleep 2
tmux capture-pane -t t_cli -p
# Expected: new session forked from the specified session

tmux kill-session -t t_cli
rm -rf /tmp/cli_plugin_test
```
