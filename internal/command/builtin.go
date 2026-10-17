package command

import (
	_ "embed"
	"fmt"
)

// WrapInvocation envelopes a workflow body in the <custom-command> tag expected
// by the skill-invocation pipeline. Centralizing the envelope keeps
// user-defined custom commands consistent.
func WrapInvocation(name, body string) string {
	return fmt.Sprintf("<custom-command name=%q>\n%s\n</custom-command>", name, body)
}

//go:embed prompts/simplify.md
var simplifyPrompt string

//go:embed prompts/plan.md
var planPrompt string

//go:embed prompts/graph.md
var graphPrompt string

//go:embed prompts/context-generate.md
var contextGeneratePrompt string

// ContextGeneratePrompt returns the embedded PROJECT_CONTEXT_ARCHITECT workflow body
// used by /init to generate AGENTS.md and the .agents/ documentation set.
func ContextGeneratePrompt() string { return contextGeneratePrompt }

// builtinPromptCommands are slash commands that ship with Packboy Builder as embedded
// markdown workflows rather than Go handlers. They dispatch through the same
// <custom-command> pipeline as user-defined commands, and a user or project
// command with the same name takes precedence — customizing a shipped
// workflow is just dropping a file into .pcb/commands/.
func builtinPromptCommands() []CustomCommand {
	return []CustomCommand{
		{
			Name:        "simplify",
			Description: "Review the changed code with 4 parallel cleanup agents (reuse, simplification, efficiency, altitude), then apply the fixes",
			Body:        simplifyPrompt,
			Scope:       scopeBuiltin,
		},
		{
			Name:        "plan",
			Description: "Plan a feature/change — gather knowledge to ≥90% confidence, ask clarifying questions if below threshold, then write a grounded plan to notes/active/",
			Body:        planPrompt,
			Scope:       scopeBuiltin,
		},
		{
			Name:        "graph",
			Description: "Graph engineering entry point — knowledge graphs (ontology, extraction, fusion, GraphRAG) + task graphs (diamond, stop rule, human gate)",
			Body:        graphPrompt,
			Scope:       scopeBuiltin,
		},
	}
}
