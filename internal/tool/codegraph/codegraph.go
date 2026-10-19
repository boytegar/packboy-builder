package codegraph

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/indexer"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconCodeGraph = "🕸️"

func init() {
	tool.Register(NewCodeGraphTool())
}

type CodeGraphTool struct{}

func NewCodeGraphTool() *CodeGraphTool {
	return &CodeGraphTool{}
}

func (t *CodeGraphTool) Name() string { return tool.ToolCodeGraph }

func (t *CodeGraphTool) Description() string {
	return `Code graph and symbol navigation engine. Query symbols, find usages, call hierarchy, blast radius, and text search from the SQLite index in .pcb/code_index.db.

Actions:
- "search_symbols": find functions, structs, classes, variables by name/kind/path.
- "find_usages": find all references to a symbol across files.
- "get_callers": find functions calling a specific function.
- "get_callees": find functions called by a specific function.
- "get_dependents": find files importing a specific package/path.
- "search_text": fast code search across repository files.
- "reindex": rebuild or refresh the codebase index now.`
}

func (t *CodeGraphTool) Icon() string { return IconCodeGraph }

func (t *CodeGraphTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"search_symbols", "find_usages", "get_callers", "get_callees", "get_dependents", "search_text", "reindex"},
					"description": "The code graph action to perform.",
				},
				"query": map[string]any{
					"type":        "string",
					"description": "Search query for symbol name or text search.",
				},
				"symbol": map[string]any{
					"type":        "string",
					"description": "Symbol or function name for usages, callers, callees.",
				},
				"kind": map[string]any{
					"type":        "string",
					"enum":        []string{"function", "method", "struct", "interface", "class", "type", "variable", "constant"},
					"description": "Filter symbols by kind (for search_symbols).",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Path prefix filter or import target (for get_dependents).",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "Max results to return (default 50, max 100).",
				},
			},
			"required": []string{"action"},
		},
	}
}

func (t *CodeGraphTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	action, _ := params["action"].(string)
	if action == "" {
		return toolresult.NewErrorResult(t.Name(), "action parameter is required")
	}

	eng := indexer.Default()
	var closeOnExit bool
	if eng == nil || eng.Root != cwd {
		var err error
		eng, err = indexer.NewEngine(cwd)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("failed to open code index: %v", err))
		}
		closeOnExit = true
	}
	if closeOnExit {
		defer eng.Close()
	}

	limit := 50
	if l, ok := params["limit"].(float64); ok && l > 0 {
		limit = int(l)
	}

	switch action {
	case "search_symbols":
		query, _ := params["query"].(string)
		kind, _ := params["kind"].(string)
		pathPrefix, _ := params["path"].(string)
		syms, err := eng.SearchSymbols(ctx, query, kind, pathPrefix, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("search symbols: %v", err))
		}
		return t.jsonResult(syms)

	case "find_usages":
		sym, _ := params["symbol"].(string)
		if sym == "" {
			sym, _ = params["query"].(string)
		}
		if sym == "" {
			return toolresult.NewErrorResult(t.Name(), "symbol parameter is required for find_usages")
		}
		usages, err := eng.FindUsages(ctx, sym, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("find usages: %v", err))
		}
		return t.jsonResult(usages)

	case "get_callers":
		callee, _ := params["symbol"].(string)
		if callee == "" {
			callee, _ = params["query"].(string)
		}
		if callee == "" {
			return toolresult.NewErrorResult(t.Name(), "symbol parameter is required for get_callers")
		}
		callers, err := eng.GetCallers(ctx, callee, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("get callers: %v", err))
		}
		return t.jsonResult(callers)

	case "get_callees":
		caller, _ := params["symbol"].(string)
		if caller == "" {
			caller, _ = params["query"].(string)
		}
		if caller == "" {
			return toolresult.NewErrorResult(t.Name(), "symbol parameter is required for get_callees")
		}
		callees, err := eng.GetCallees(ctx, caller, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("get callees: %v", err))
		}
		return t.jsonResult(callees)

	case "get_dependents":
		target, _ := params["path"].(string)
		if target == "" {
			target, _ = params["query"].(string)
		}
		if target == "" {
			return toolresult.NewErrorResult(t.Name(), "path/query parameter is required for get_dependents")
		}
		deps, err := eng.GetDependents(ctx, target, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("get dependents: %v", err))
		}
		return t.jsonResult(deps)

	case "search_text":
		query, _ := params["query"].(string)
		if query == "" {
			return toolresult.NewErrorResult(t.Name(), "query parameter is required for search_text")
		}
		matches, err := eng.SearchText(ctx, query, limit)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("search text: %v", err))
		}
		return t.jsonResult(matches)

	case "reindex":
		err := eng.IndexAll(ctx, nil)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("reindex failed: %v", err))
		}
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("Code index rebuilt successfully at %s", filepath.Join(cwd, ".pcb", "code_index.db")),
		}

	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("unknown action: %s", action))
	}
}

func (t *CodeGraphTool) jsonResult(v any) toolresult.ToolResult {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("marshal result: %v", err))
	}
	return toolresult.ToolResult{
		Success: true,
		Output:  string(data),
	}
}
