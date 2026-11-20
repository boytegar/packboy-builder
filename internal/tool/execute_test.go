package tool

import (
	"context"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

type testPermissionAwareTool struct{}

func (t *testPermissionAwareTool) Name() string        { return "TestPermissionAwareTool" }
func (t *testPermissionAwareTool) Description() string { return "test tool" }
func (t *testPermissionAwareTool) Icon() string        { return "t" }
func (t *testPermissionAwareTool) Schema() core.ToolSchema {
	return core.ToolSchema{Name: "TestPermissionAwareTool", Description: "test tool"}
}
func (t *testPermissionAwareTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return toolresult.ToolResult{Success: true, Output: "execute"}
}
func (t *testPermissionAwareTool) RequiresPermission() bool { return true }
func (t *testPermissionAwareTool) PreparePermission(ctx context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	return nil, nil
}
func (t *testPermissionAwareTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return toolresult.ToolResult{Success: true, Output: "approved"}
}

type argumentTestTool struct {
	testPermissionAwareTool
	schema core.ToolSchema
	called bool
}

func (t *argumentTestTool) Name() string            { return t.schema.Name }
func (t *argumentTestTool) Schema() core.ToolSchema { return t.schema }
func (t *argumentTestTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	t.called = true
	return toolresult.ToolResult{Success: true}
}

func TestRequiredArgumentsBeforeExecution(t *testing.T) {
	for _, required := range []any{[]string{"file_path"}, []any{"file_path"}} {
		for _, input := range []string{"", `{}`, `null`, `{"file_path":null}`, `{"file_path":42}`, `{"file_path":""}`, `{"file_path":"  "}`} {
			t.Run(input, func(t *testing.T) {
				inner := &argumentTestTool{schema: core.ToolSchema{Name: "ArgumentTest", Parameters: map[string]any{
					"required":   required,
					"properties": map[string]any{"file_path": map[string]any{"type": "string", "minLength": 1}},
				}}}
				Register(inner)
				t.Cleanup(func() { Unregister(inner.Name()) })
				if _, err := PrepareToolCall(core.ToolCall{Name: inner.Name(), Input: input}, nil); err == nil || !strings.Contains(err.Error(), "file_path") || !strings.Contains(err.Error(), "Reissue") {
					t.Fatalf("expected actionable argument error, got %v", err)
				}
				params, err := core.ParseToolInput(input)
				if err != nil {
					t.Fatal(err)
				}
				_, err = AdaptTool(inner, inner.schema, nil).Execute(context.Background(), params)
				if err == nil || inner.called {
					t.Fatalf("invalid call executed: called=%v err=%v", inner.called, err)
				}
			})
		}
	}
}

func TestRequiredArgumentsAllowEmptyContentAndNoArgumentTools(t *testing.T) {
	for _, schema := range []core.ToolSchema{
		{Name: "ArgumentTest"},
		{Name: "ArgumentTest", Parameters: map[string]any{"required": []string{"content"}, "properties": map[string]any{"content": map[string]any{"type": "string"}}}},
	} {
		inner := &argumentTestTool{schema: schema}
		Register(inner)
		_, err := PrepareToolCall(core.ToolCall{Name: inner.Name(), Input: `{"content":""}`}, nil)
		Unregister(inner.Name())
		if err != nil {
			t.Fatal(err)
		}
	}
}

type testMCPExecutor struct {
	handled bool
}

func (e *testMCPExecutor) IsMCPTool(name string) bool {
	return name == "mcp__test__tool"
}

func (e *testMCPExecutor) ExecuteMCP(ctx context.Context, name string, params map[string]any) (toolresult.ToolResult, error) {
	e.handled = true
	return toolresult.ToolResult{Success: true, Output: "mcp"}, nil
}

func TestPrepareToolCallParsesAndResolvesBuiltInTool(t *testing.T) {
	Register(&testPermissionAwareTool{})
	t.Cleanup(func() { Unregister("TestPermissionAwareTool") })

	prepared, err := PrepareToolCall(core.ToolCall{
		ID:    "tc5",
		Name:  "TestPermissionAwareTool",
		Input: `{"path":"x"}`,
	}, nil)
	if err != nil {
		t.Fatalf("PrepareToolCall returned error: %v", err)
	}
	if prepared.Tool == nil {
		t.Fatal("expected resolved tool")
	}
	if prepared.Params["path"] != "x" {
		t.Fatalf("unexpected params: %#v", prepared.Params)
	}
}

func TestPrepareToolCallResolvesMCPTool(t *testing.T) {
	mcpExec := &testMCPExecutor{}

	prepared, err := PrepareToolCall(core.ToolCall{
		ID:    "tc6",
		Name:  "mcp__test__tool",
		Input: `{"query":"ok"}`,
	}, mcpExec)
	if err != nil {
		t.Fatalf("PrepareToolCall returned error: %v", err)
	}
	if !prepared.IsMCP {
		t.Fatal("expected MCP tool to be marked")
	}
	if prepared.Params["query"] != "ok" {
		t.Fatalf("unexpected params: %#v", prepared.Params)
	}
}
