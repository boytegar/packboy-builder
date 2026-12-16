package agent

import (
	"strings"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
)

// AgentTool describes itself with the available-agents directory embedded when
// one is supplied at build time.
var _ tool.AgentDirectoryAwareTool = (*AgentTool)(nil)

// Schema returns the model-facing tool definition for Agent, without an
// available-agents directory. GetToolSchemasWith injects the directory via
// SchemaWithAgentDirectory when one is available.
func (t *AgentTool) Schema() core.ToolSchema {
	canWrite := t.executor == nil || t.executor.CanSpawnWriteSubagent()
	return agentSchemaWithMode("", canWrite)
}

// SchemaWithAgentDirectory returns the Agent schema with the available-agents
// directory embedded in the description. It satisfies tool.AgentDirectoryAwareTool
// so the schema follows the live agent catalog on each rebuild. An empty
// directory yields the same result as Schema.
func (t *AgentTool) SchemaWithAgentDirectory(agentDirectory string) core.ToolSchema {
	canWrite := t.executor == nil || t.executor.CanSpawnWriteSubagent()
	return agentSchemaWithMode(agentDirectory, canWrite)
}

// agentSchema builds the Agent tool schema with the given agent-directory body
// embedded directly in the description.
func agentSchema(agentDirectory string) core.ToolSchema {
	return agentSchemaWithMode(agentDirectory, true)
}

// agentSchemaWithMode builds the Agent tool schema respecting whether write subagents
// are permitted in the current session mode.
func agentSchemaWithMode(agentDirectory string, canWrite bool) core.ToolSchema {
	agentDirectory = strings.TrimSpace(agentDirectory)

	var sb strings.Builder
	sb.WriteString("Launch a subagent only when separate context or parallel execution materially helps. Handle clear, bounded work directly, even when it requires multiple tool calls.\n\n")
	if agentDirectory != "" {
		sb.WriteString("Available agent definitions:\n\n")
		sb.WriteString(agentDirectory)
		sb.WriteString("\n\n")
	}
	if canWrite {
		sb.WriteString("Brief the agent with focused context: state the objective/question, relevant paths or symbols, known context, constraints, stop condition, and concise output format (include file:line refs). Always name the exact target/fallback file path(s) the agent must analyse, plus the files related to each one (callers, implementations, tests, configs). Do not ask it to broadly search the codebase. Prefer omitting max_steps (0) to let subagents complete without step limits. Use explore for read-only investigation and edit for file changes.\n\n")
	} else {
		sb.WriteString("Brief the agent with focused context: state the objective/question, relevant paths or symbols, known context, constraints, stop condition, and concise output format (include file:line refs). Always name the exact target/fallback file path(s) the agent must analyse, plus the files related to each one (callers, implementations, tests, configs). Do not ask it to broadly search the codebase. Prefer omitting max_steps (0) to let subagents complete without step limits. In default mode, subagents are strictly explore-only (read-only) for research and exploration — never delegate implementation, writing, editing, or testing to subagents. Perform all code changes and test runs directly yourself.\n\n")
	}
	sb.WriteString("Launch independent agents concurrently. Never run agents in the background: leave run_in_background unset (false) and use foreground subagents only — their result returns in the same turn. Verify the result before reporting it. Brief the agent with all context it needs to succeed.")

	params := agentToolParameters
	if !canWrite {
		params = agentToolParametersDefaultMode
	}

	return core.ToolSchema{
		Name:        "Agent",
		Description: sb.String(),
		Parameters:  params,
	}
}

var agentToolParameters = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"prompt": map[string]any{
			"type":        "string",
			"description": "Focused task brief: what to find/answer; scope (paths, packages, or symbols); known context; constraints; stop condition; expected concise output with file:line references. Always name the exact fallback file path(s) to analyse so the agent avoids blind searching.",
		},
		"description": map[string]any{
			"type":        "string",
			"description": "A short (3-5 word) description of the task",
		},
		"name": map[string]any{
			"type":        "string",
			"description": "Required built-in role: implementer, planner, explorer, or reviewer.",
			"enum":        []string{"implementer", "planner", "explorer", "reviewer"},
		},
		"run_in_background": map[string]any{
			"type":        "boolean",
			"description": "Do not use. Background tasks are disabled in this harness — leave unset; the subagent runs in the foreground and its result returns in the same turn.",
		},
		"max_steps": map[string]any{
			"type":        "number",
			"description": "Maximum number of LLM inference steps. Omit (or 0) for unlimited steps (recommended to prevent premature step exhaustion); values below the safe minimum are clamped to 10.",
		},
		"write_paths": map[string]any{
			"type": "array", "items": map[string]any{"type": "string"},
			"description": "Required for implementer in edit mode: explicit workspace-relative file paths; no directories or globs.",
		},
		"mode": map[string]any{
			"type":        "string",
			"description": "Default and explore are read-only. Edit is restricted to implementer in swarm mode with write_paths.",
			"enum":        []string{"explore", "edit", "default"},
		},
		"complexity": map[string]any{
			"type":        "string",
			"description": "Choose complexity from the scope of the task brief, not its length. It controls reasoning depth and the default tool-use budget: light for simple lookups, medium for typical tasks, heavy for multi-file or architectural investigations. Explicit agent tool budgets still apply.",
			"enum":        []string{"light", "medium", "heavy"},
		},
	},
	"required": []string{"name", "description", "prompt"},
}

var agentToolParametersDefaultMode = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"prompt": map[string]any{
			"type":        "string",
			"description": "Focused task brief: what to find/answer; scope (paths, packages, or symbols); known context; constraints; stop condition; expected concise output with file:line references. Always name the exact fallback file path(s) to analyse so the agent avoids blind searching.",
		},
		"description": map[string]any{
			"type":        "string",
			"description": "A short (3-5 word) description of the task",
		},
		"name": map[string]any{
			"type":        "string",
			"description": "Required built-in role: implementer, planner, explorer, or reviewer.",
			"enum":        []string{"implementer", "planner", "explorer", "reviewer"},
		},
		"run_in_background": map[string]any{
			"type":        "boolean",
			"description": "Do not use. Background tasks are disabled in this harness — leave unset; the subagent runs in the foreground and its result returns in the same turn.",
		},
		"max_steps": map[string]any{
			"type":        "number",
			"description": "Maximum number of LLM inference steps. Omit (or 0) for unlimited steps (recommended to prevent premature step exhaustion); values below the safe minimum are clamped to 10.",
		},
		"mode": map[string]any{
			"type":        "string",
			"description": "Permission mode for the spawned agent: explore = read-only (default mode only allows explore); edit = can modify files (swarm mode only); default = explore.",
			"enum":        []string{"explore", "edit", "default"},
		},
		"complexity": map[string]any{
			"type":        "string",
			"description": "Choose complexity from the scope of the task brief, not its length. It controls reasoning depth and the default tool-use budget: light for simple lookups, medium for typical tasks, heavy for multi-file or architectural investigations. Explicit agent tool budgets still apply.",
			"enum":        []string{"light", "medium", "heavy"},
		},
	},
	"required": []string{"name", "description", "prompt"},
}

// Schema returns the model-facing tool definition for AgentStop.
func (t *AgentStopTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: t.Name(),
		Description: `Stops a running background agent.

Only use the exact task_id returned when that agent was started. This tool cannot stop background Bash commands; use the process-group command reported by Bash instead.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"task_id": map[string]any{
					"type":        "string",
					"description": "The exact Task ID of the running background agent to stop.",
				},
				"reason": map[string]any{
					"type":        "string",
					"description": "Optional concise reason for stopping the agent.",
				},
			},
			"required": []string{"task_id"},
		},
	}
}

// Schema returns the model-facing tool definition for SendMessage.
func (t *SendMessageTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "SendMessage",
		Description: `Send a message to another agent, routed by the broker. The message lands in the recipient's inbox and is read at its next step (a running subagent) or turn boundary (the main conversation).

Recipients (to):
- a running subagent's task id — steer or add information to a subagent that is still working.
- "main" — from inside a subagent, send an interim note to the main conversation without ending your run.

Notes:
- Delivery is best-effort: a subagent that has finished (or never takes another step) will not see the message. A subagent's final result comes back on its own when it completes — do not use SendMessage for it.
- The recipient sees the message as a user turn — make it self-contained.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"to": map[string]any{
					"type":        "string",
					"description": "Recipient address: a running subagent's task id, or \"main\".",
				},
				"message": map[string]any{
					"type":        "string",
					"description": "The message to deliver. Self-contained — the recipient reads it as a user turn.",
				},
			},
			"required": []string{"to", "message"},
		},
	}
}
