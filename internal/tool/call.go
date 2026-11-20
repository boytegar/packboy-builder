package tool

import (
	"context"
	"fmt"
	"strings"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

// PreparedToolCall is a parsed and validated tool call that can be reused
// across permission checks, interactive handling, and execution.
type PreparedToolCall struct {
	Call   core.ToolCall
	Params map[string]any
	Tool   Tool
	IsMCP  bool
}

// PrepareToolCall parses tool input and resolves the call target against either
// the built-in tool registry or the provided MCP executor.
func PrepareToolCall(tc core.ToolCall, mcpExec MCPExecutor) (*PreparedToolCall, error) {
	params, err := core.ParseToolInput(tc.Input)
	if err != nil {
		return nil, fmt.Errorf("error parsing tool input: %w", err)
	}

	if resolved, ok := Get(tc.Name); ok {
		if err := validateRequiredArguments(resolved.Schema(), params); err != nil {
			return nil, err
		}
		return &PreparedToolCall{
			Call:   tc,
			Params: params,
			Tool:   resolved,
		}, nil
	}

	if mcpExec != nil && mcpExec.IsMCPTool(tc.Name) {
		return &PreparedToolCall{
			Call:   tc,
			Params: params,
			IsMCP:  true,
		}, nil
	}

	return nil, fmt.Errorf("unknown tool: %s", tc.Name)
}

// validateRequiredArguments is a preflight check, not a full JSON Schema engine.
// Keep empty strings valid unless the schema forbids them (e.g. empty file content).
// Error messages contain field names only, never potentially sensitive values.
func validateRequiredArguments(schema core.ToolSchema, params map[string]any) error {
	parameters, _ := schema.Parameters.(map[string]any)
	var required []string
	switch v := parameters["required"].(type) {
	case []string:
		required = v
	case []any:
		for _, item := range v {
			if name, ok := item.(string); ok {
				required = append(required, name)
			}
		}
	}
	properties, _ := parameters["properties"].(map[string]any)
	for _, name := range required {
		value, present := params[name]
		property, _ := properties[name].(map[string]any)
		reason := ""
		if !present || value == nil {
			reason = "is required"
		} else if property["type"] == "string" {
			text, ok := value.(string)
			if !ok {
				reason = "must be a string"
			} else if min := GetInt(property, "minLength", 0); min > 0 && len([]rune(strings.TrimSpace(text))) < min {
				reason = "must not be empty or whitespace"
			}
		}
		if reason != "" {
			return fmt.Errorf("invalid arguments for %s: %s %s. Reissue %s with complete arguments; do not repeat the unchanged call", schema.Name, name, reason, schema.Name)
		}
	}
	return nil
}

// Execute runs a prepared tool call against its resolved implementation.
func (p *PreparedToolCall) Execute(ctx context.Context, cwd string, approved bool, mcpExec MCPExecutor) (toolresult.ToolResult, error) {
	if p == nil {
		return toolresult.ToolResult{}, fmt.Errorf("prepared tool call is nil")
	}

	if p.IsMCP {
		if mcpExec == nil {
			return toolresult.ToolResult{}, fmt.Errorf("mcp executor not configured for tool: %s", p.Call.Name)
		}
		return mcpExec.ExecuteMCP(ctx, p.Call.Name, p.Params)
	}

	if p.Tool == nil {
		return toolresult.ToolResult{}, fmt.Errorf("tool not resolved: %s", p.Call.Name)
	}

	if approved {
		if pat, ok := p.Tool.(PermissionAwareTool); ok && pat.RequiresPermission() {
			return pat.ExecuteApproved(ctx, p.Params, cwd), nil
		}
	}

	return p.Tool.Execute(ctx, p.Params, cwd), nil
}
