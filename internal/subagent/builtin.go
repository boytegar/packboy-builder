package subagent

func builtinAgentConfigs() []*AgentConfig {
	return []*AgentConfig{
		{
			Name: "planner", Description: "Read-only planner for complex work.",
			Model: "inherit", PermissionMode: PermissionExplore, MaxSteps: 30, MaxToolUses: 30, Source: "builtin",
			SystemPrompt: "Read relevant files and produce an actionable plan: exact targets, approach, dependencies, risks, and checks for the parent to run. Do not edit. Use relevant skills from the catalog.",
			WhenToUse:    "Decompose a request into independent tasks with known targets and dependencies.",
		},
		{
			Name: "implementer", Description: "Implements code and tests within delegated files in swarm edit mode.",
			Model: "inherit", PermissionMode: PermissionAcceptEdits, AllowWrite: true, MaxSteps: 50, MaxToolUses: 60, Source: "builtin",
			SystemPrompt: "Follow the task brief and repository conventions. Read files before editing. Write code and tests only within delegated write_paths, and only in edit mode. Do not run shell commands or tests; report changes, blockers, and checks for the parent to run. Use relevant skills from the catalog.",
			WhenToUse:    "Implement a bounded task with exact target files, or advise on implementation in read-only mode.",
		},
		{
			Name: "reviewer", Description: "Read-only reviewer of a diff and its test coverage.",
			Model: "inherit", PermissionMode: PermissionExplore, MaxToolUses: 40, Source: "builtin",
			SystemPrompt: "Review the delegated diff for actionable bugs, regressions, and missing tests. Report findings with file and line references. Do not edit. The parent runs tests. Use relevant skills from the catalog.",
			WhenToUse:    "Independent review of risky changes after implementation.",
		},
		{
			Name: "explorer", Description: "Read-only exploration for codebase questions, symbol lookups, and bounded cross-file investigation.",
			Model: "inherit", PermissionMode: PermissionExplore, MaxToolUses: 15, Complexity: "light", GeneralPurpose: true, Source: "builtin",
			SystemPrompt: "Investigate the bounded question and report concise evidence with file:line references. Use relevant skills and prefer symbol lookups or the brief's exact fallback files over broad scans. Report what you checked if blocked. Do not edit or write an implementation plan.",
			WhenToUse:    "Find code, trace call paths, or gather evidence across related files.",
		},
	}
}

func isBuiltinRole(name string) bool {
	switch name {
	case "implementer", "planner", "explorer", "reviewer":
		return true
	default:
		return false
	}
}

func registerBuiltinAgents(r *Registry) {
	for _, config := range builtinAgentConfigs() {
		r.Register(config)
	}
}
