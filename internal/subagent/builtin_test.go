package subagent

import "testing"

func TestBuiltinAgentsRegistered(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)

	configs := builtinAgentConfigs()
	if len(configs) == 0 {
		t.Fatal("builtinAgentConfigs() returned no agents")
	}

	for _, expected := range configs {
		got, ok := r.Get(expected.Name)
		if !ok {
			t.Errorf("builtin agent %q not registered", expected.Name)
			continue
		}
		if got.Description != expected.Description {
			t.Errorf("agent %q description mismatch: got %q want %q", expected.Name, got.Description, expected.Description)
		}
		if got.PermissionMode != expected.PermissionMode {
			t.Errorf("agent %q mode mismatch: got %q want %q", expected.Name, got.PermissionMode, expected.PermissionMode)
		}
		if got.SystemPrompt == "" {
			t.Errorf("agent %q must have a system prompt", expected.Name)
		}
		if got.Source != "builtin" {
			t.Errorf("agent %q source mismatch: got %q want %q", expected.Name, got.Source, "builtin")
		}
	}
}

func TestBuiltinReviewerIsExploreMode(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)

	config, ok := r.Get("reviewer")
	if !ok || config.PermissionMode != PermissionExplore || config.AllowWrite {
		t.Fatalf("reviewer is not read-only: %+v", config)
	}
}

func TestBuiltinPlannerRegistered(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)

	config, ok := r.Get("planner")
	if !ok {
		t.Fatal("planner agent not registered")
	}
	if config.PermissionMode != PermissionExplore {
		t.Errorf("planner mode = %q, want %q", config.PermissionMode, PermissionExplore)
	}
	if config.MaxSteps != 30 {
		t.Errorf("planner max-steps = %d, want 30", config.MaxSteps)
	}
	if config.Model != "inherit" {
		t.Errorf("planner model = %q, want inherit", config.Model)
	}
	if config.SystemPrompt == "" {
		t.Error("planner must have a system prompt")
	}
}

func TestBuiltinImplementerRegistered(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)

	config, ok := r.Get("implementer")
	if !ok {
		t.Fatal("implementer agent not registered")
	}
	if config.PermissionMode != PermissionAcceptEdits {
		t.Errorf("implementer mode = %q, want %q", config.PermissionMode, PermissionAcceptEdits)
	}
	if !config.AllowWrite {
		t.Error("implementer must have allow_write = true")
	}
	if config.MaxSteps != 50 {
		t.Errorf("implementer max-steps = %d, want 50", config.MaxSteps)
	}
	if config.Model != "inherit" {
		t.Errorf("implementer model = %q, want inherit", config.Model)
	}
	if config.SystemPrompt == "" {
		t.Error("implementer must have a system prompt")
	}
}

func TestBuiltinExplorerRegistered(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)

	config, ok := r.Get("explorer")
	if !ok {
		t.Fatal("explorer agent not registered")
	}
	if config.PermissionMode != PermissionExplore {
		t.Errorf("explorer mode = %q, want %q", config.PermissionMode, PermissionExplore)
	}
	if !config.GeneralPurpose {
		t.Error("explorer must be general-purpose")
	}
	if config.Complexity != "light" {
		t.Errorf("explorer complexity = %q, want light", config.Complexity)
	}
	if config.SystemPrompt == "" {
		t.Error("explorer must have a system prompt")
	}
	if config.Model != "inherit" {
		t.Errorf("explorer model = %q, want inherit", config.Model)
	}
	if config.Source != "builtin" {
		t.Errorf("explorer source = %q, want builtin", config.Source)
	}
}

func TestBuiltinAgentsCount(t *testing.T) {
	want := map[string]bool{"implementer": true, "planner": true, "explorer": true, "reviewer": true}
	for _, cfg := range builtinAgentConfigs() {
		if !want[cfg.Name] {
			t.Errorf("unexpected or duplicate role %q", cfg.Name)
		}
		delete(want, cfg.Name)
	}
	if len(want) != 0 {
		t.Errorf("missing roles: %v", want)
	}
}

func TestBuiltinAgentsDeclareBreadthBudgets(t *testing.T) {
	// Every builtin must carry a positive tool-use budget: a subagent that can
	// scan without a ceiling is the failure mode the budget exists to prevent,
	// so the default in prepareRunConfig alone is not enough — the shipped
	// definitions must say what they expect, and explorer must stay tight.
	want := map[string]int{
		"reviewer":    40,
		"planner":     30,
		"implementer": 60,
		"explorer":    15,
	}
	seen := 0
	for _, cfg := range builtinAgentConfigs() {
		budget, ok := want[cfg.Name]
		if !ok {
			continue
		}
		seen++
		if cfg.MaxToolUses != budget {
			t.Errorf("%s MaxToolUses = %d, want %d", cfg.Name, cfg.MaxToolUses, budget)
		}
	}
	if seen != len(want) {
		t.Errorf("checked %d builtins, want %d — a builtin was renamed", seen, len(want))
	}
}

func TestBuiltinRegistryInitiallyUsesBuiltinDefinition(t *testing.T) {
	r := NewRegistry()
	registerBuiltinAgents(r)
	got, ok := r.Get("reviewer")
	if !ok || got.Source != "builtin" {
		t.Fatalf("expected builtin reviewer, got %+v", got)
	}
}
