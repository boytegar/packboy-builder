package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool"
)

type recordingExecutor struct {
	selectedAgentName string
	configOK          bool
	resolvedConfig    any
	runReq            tool.AgentExecRequest
	canSpawnWrite     bool
	permMode          string
	allowWrite        bool
}

func (e *recordingExecutor) Run(_ context.Context, req tool.AgentExecRequest) (*tool.AgentExecResult, error) {
	e.runReq = req
	return &tool.AgentExecResult{Success: true, Content: "done"}, nil
}
func (e *recordingExecutor) RunBackground(req tool.AgentExecRequest) (tool.AgentTaskInfo, error) {
	e.runReq = req
	return tool.AgentTaskInfo{TaskID: "task-1", AgentName: req.Agent}, nil
}
func (e *recordingExecutor) GetAgentConfig(name string) (tool.AgentConfigInfo, bool) {
	e.selectedAgentName = name
	if !e.configOK {
		return tool.AgentConfigInfo{}, false
	}
	mode := e.permMode
	if mode == "" {
		mode = "default"
	}
	return tool.AgentConfigInfo{Name: name, PermissionMode: mode, AllowWrite: e.allowWrite}, true
}
func (e *recordingExecutor) ResolveAgentSelection(name string) (tool.AgentConfigInfo, any, bool) {
	e.selectedAgentName = name
	if !e.configOK {
		return tool.AgentConfigInfo{}, nil, false
	}
	mode := e.permMode
	if mode == "" {
		mode = "default"
	}
	return tool.AgentConfigInfo{Name: name, PermissionMode: mode, AllowWrite: e.allowWrite}, e.resolvedConfig, true
}
func (e *recordingExecutor) GetParentModelID() string                              { return "parent-model" }
func (e *recordingExecutor) SwapRunModelByName(_ context.Context, _, _ string) int { return 0 }
func (e *recordingExecutor) CanSpawnWriteSubagent() bool                           { return e.canSpawnWrite }

type interruptedExecutor struct {
	recordingExecutor
	result *tool.AgentExecResult
	err    error
}

func (e *interruptedExecutor) Run(context.Context, tool.AgentExecRequest) (*tool.AgentExecResult, error) {
	return e.result, e.err
}

func TestForegroundAgentExposesIncompleteResultsToParent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *tool.AgentExecResult
		err    error
		want   []string
	}{
		{
			name: "provider fails after progress",
			result: &tool.AgentExecResult{
				Content: "verified behavior", OutputFile: "/tmp/agent.jsonl", PartialEvidence: "file.go:42",
			},
			err:  errors.New("provider rate limit"),
			want: []string{"Status: incomplete", "verified behavior", "/tmp/agent.jsonl", "file.go:42", "Error: provider rate limit"},
		},
		{
			name:   "tool budget without summary",
			result: &tool.AgentExecResult{PartialEvidence: "file.go:27", Error: "reached tool-use budget"},
			want:   []string{"Status: incomplete", "file.go:27", "Error: reached tool-use budget"},
		},
		{
			name: "early failure without result",
			err:  errors.New("setup failed"),
			want: []string{"Error: agent execution failed: setup failed"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agentTool := NewAgentTool()
			agentTool.SetExecutor(&interruptedExecutor{recordingExecutor: recordingExecutor{configOK: true}, result: tc.result, err: tc.err})
			result := agentTool.Execute(context.Background(), map[string]any{"prompt": "Inspect target.go"}, ".")
			if result.Success {
				t.Fatal("incomplete agent run reported success")
			}
			text := result.FormatForLLM()
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("parent output %q missing %q", text, want)
				}
			}
		})
	}
}

func TestAgentToolUsesOptionalName(t *testing.T) {
	executor := &recordingExecutor{configOK: true}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)
	params := map[string]any{
		"name":        "project-reviewer",
		"description": "Review changes",
		"prompt":      "Inspect the diff",
	}

	if _, err := agentTool.PreparePermission(context.Background(), params, "."); err != nil {
		t.Fatalf("PreparePermission() error: %v", err)
	}
	if executor.selectedAgentName != "project-reviewer" {
		t.Fatalf("config lookup name = %q, want project-reviewer", executor.selectedAgentName)
	}

	result := agentTool.Execute(context.Background(), params, ".")
	if !result.Success {
		t.Fatalf("Execute() failed: %s", result.Error)
	}
	if executor.runReq.Agent != "project-reviewer" {
		t.Fatalf("execution agent name = %q, want project-reviewer", executor.runReq.Agent)
	}
}

func TestAgentToolApprovedParamsCarryResolvedConfiguration(t *testing.T) {
	config := &struct{ Name string }{Name: "project-reviewer"}
	executor := &recordingExecutor{configOK: true, resolvedConfig: config}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)
	params := map[string]any{
		"name":   "project-reviewer",
		"prompt": "Inspect the diff",
	}
	if _, err := agentTool.PreparePermission(context.Background(), params, "."); err != nil {
		t.Fatalf("PreparePermission() error: %v", err)
	}

	result := agentTool.ExecuteApproved(context.Background(), params, ".")
	if !result.Success {
		t.Fatalf("ExecuteApproved() failed: %s", result.Error)
	}
	if executor.runReq.ResolvedAgentConfig != config {
		t.Fatalf("execution config = %#v, want approved snapshot %#v", executor.runReq.ResolvedAgentConfig, config)
	}
}

func TestAgentToolOmittedNameStaysEmpty(t *testing.T) {
	executor := &recordingExecutor{configOK: true}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)
	params := map[string]any{"description": "Inspect code", "prompt": "Find references"}

	if _, err := agentTool.PreparePermission(context.Background(), params, "."); err != nil {
		t.Fatalf("PreparePermission() error: %v", err)
	}
	if executor.selectedAgentName != "" {
		t.Fatalf("omitted name lookup = %q, want empty", executor.selectedAgentName)
	}
	agentTool.Execute(context.Background(), params, ".")
	if executor.runReq.Agent != "" {
		t.Fatalf("omitted execution name = %q, want empty", executor.runReq.Agent)
	}
}

func TestAgentToolAcceptsUnknownNameAsDisplayLabel(t *testing.T) {
	fallbackConfig := &struct{ Template string }{Template: "default"}
	executor := &recordingExecutor{configOK: true, resolvedConfig: fallbackConfig}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)
	params := map[string]any{
		"name":              "autopilot-suggestion",
		"description":       "Trace autopilot suggestions",
		"prompt":            "Trace the suggestion flow",
		"run_in_background": true,
	}

	permission, err := agentTool.PreparePermission(context.Background(), params, ".")
	if err != nil {
		t.Fatalf("display-only name should be accepted: %v", err)
	}
	if permission.AgentMeta.AgentName != "autopilot-suggestion" {
		t.Fatalf("permission agent name = %q", permission.AgentMeta.AgentName)
	}

	result := agentTool.ExecuteApproved(context.Background(), params, ".")
	if !result.Success {
		t.Fatalf("background display-only agent failed: %s", result.Error)
	}
	if executor.runReq.Agent != "autopilot-suggestion" || executor.runReq.ResolvedAgentConfig != fallbackConfig {
		t.Fatalf("execution request = %#v", executor.runReq)
	}
}

func TestAgentToolDefaultModeBlocksEditMode(t *testing.T) {
	executor := &recordingExecutor{configOK: true, canSpawnWrite: false, permMode: "explore"}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)

	params := map[string]any{
		"name":        "explorer",
		"description": "Exploration task",
		"prompt":      "Investigate codebase",
		"mode":        "edit",
	}

	_, err := agentTool.PreparePermission(context.Background(), params, ".")
	if err == nil {
		t.Fatal("PreparePermission() should fail with edit mode in default mode")
	}
	if err.Error() != tool.ErrDefaultModeExploreOnly {
		t.Fatalf("PreparePermission() error = %q, want %q", err.Error(), tool.ErrDefaultModeExploreOnly)
	}

	res := agentTool.Execute(context.Background(), params, ".")
	if res.Success {
		t.Fatal("Execute() should fail with edit mode in default mode")
	}
	if res.Error != tool.ErrDefaultModeExploreOnly {
		t.Fatalf("Execute() error = %q, want %q", res.Error, tool.ErrDefaultModeExploreOnly)
	}
}

func TestAgentToolDefaultModeBlocksWriteCapableAgent(t *testing.T) {
	executor := &recordingExecutor{configOK: true, canSpawnWrite: false, permMode: "acceptEdits", allowWrite: true}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)

	params := map[string]any{
		"name":        "implementer",
		"description": "Implement feature",
		"prompt":      "Write the code",
	}

	_, err := agentTool.PreparePermission(context.Background(), params, ".")
	if err == nil {
		t.Fatal("PreparePermission() should fail for write-capable agent in default mode")
	}
	if err.Error() != tool.ErrDefaultModeExploreOnly {
		t.Fatalf("PreparePermission() error = %q, want %q", err.Error(), tool.ErrDefaultModeExploreOnly)
	}

	res := agentTool.Execute(context.Background(), params, ".")
	if res.Success {
		t.Fatal("Execute() should fail for write-capable agent in default mode")
	}
	if res.Error != tool.ErrDefaultModeExploreOnly {
		t.Fatalf("Execute() error = %q, want %q", res.Error, tool.ErrDefaultModeExploreOnly)
	}
}

func TestAgentToolDefaultModeAllowsExploreSubagent(t *testing.T) {
	executor := &recordingExecutor{configOK: true, canSpawnWrite: false, permMode: "explore", allowWrite: false}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)

	params := map[string]any{
		"name":        "explorer",
		"description": "Explore code",
		"prompt":      "Find references",
		"mode":        "explore",
	}

	_, err := agentTool.PreparePermission(context.Background(), params, ".")
	if err != nil {
		t.Fatalf("PreparePermission() should succeed for explore subagent: %v", err)
	}

	res := agentTool.Execute(context.Background(), params, ".")
	if !res.Success {
		t.Fatalf("Execute() should succeed for explore subagent: %s", res.Error)
	}
}

func TestAgentToolSwarmModeAllowsWriteSubagent(t *testing.T) {
	executor := &recordingExecutor{configOK: true, canSpawnWrite: true, permMode: "acceptEdits", allowWrite: true}
	agentTool := NewAgentTool()
	agentTool.SetExecutor(executor)

	params := map[string]any{
		"name":        "implementer",
		"description": "Implement feature",
		"prompt":      "Write the code",
		"mode":        "edit",
	}

	_, err := agentTool.PreparePermission(context.Background(), params, ".")
	if err != nil {
		t.Fatalf("PreparePermission() should succeed in swarm mode: %v", err)
	}

	res := agentTool.Execute(context.Background(), params, ".")
	if !res.Success {
		t.Fatalf("Execute() should succeed in swarm mode: %s", res.Error)
	}
}
