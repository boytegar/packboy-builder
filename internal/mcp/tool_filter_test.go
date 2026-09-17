package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/mcp/transport"
)

// toolListTransport answers tools/list with a fixed catalog so the schema
// filter can be exercised without a live server.
type toolListTransport struct {
	tools []MCPTool
}

func (t *toolListTransport) Start(context.Context) error { return nil }
func (t *toolListTransport) Send(_ context.Context, req *transport.JSONRPCRequest) (*transport.JSONRPCResponse, error) {
	switch req.Method {
	case MethodToolsList:
		payload, err := json.Marshal(ToolsListResult{Tools: t.tools})
		if err != nil {
			return nil, err
		}
		return &transport.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: payload}, nil
	case MethodToolsCall:
		payload, err := json.Marshal(ToolResult{
			Content: []ToolResultContent{{Type: "text", Text: "ok"}},
		})
		if err != nil {
			return nil, err
		}
		return &transport.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: payload}, nil
	}
	return &transport.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID}, nil
}
func (t *toolListTransport) SendNotification(context.Context, *transport.JSONRPCNotification) error {
	return nil
}
func (t *toolListTransport) Close() error                                         { return nil }
func (t *toolListTransport) IsAlive() bool                                        { return true }
func (t *toolListTransport) SetNotificationHandler(transport.NotificationHandler) {}

// TestServerConfig_ToolFilter covers the pure predicate: allowlist, denylist,
// precedence, case-insensitivity and the unconfigured passthrough.
func TestServerConfig_ToolFilter(t *testing.T) {
	cases := []struct {
		name   string
		cfg    ServerConfig
		tool   string
		expect bool
	}{
		{"no filter allows anything", ServerConfig{}, "anything", true},
		{"allowlist admits listed", ServerConfig{Tools: []string{"get_symbol"}}, "get_symbol", true},
		{"allowlist rejects unlisted", ServerConfig{Tools: []string{"get_symbol"}}, "analyze", false},
		{"allowlist is case-insensitive", ServerConfig{Tools: []string{"Get_Symbol"}}, "get_symbol", true},
		{"denylist rejects listed", ServerConfig{DisabledTools: []string{"analyze"}}, "analyze", false},
		{"denylist admits unlisted", ServerConfig{DisabledTools: []string{"analyze"}}, "get_symbol", true},
		{"denylist beats allowlist", ServerConfig{
			Tools:         []string{"analyze"},
			DisabledTools: []string{"analyze"},
		}, "analyze", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.AllowsTool(tc.tool); got != tc.expect {
				t.Errorf("AllowsTool(%q) = %v, want %v", tc.tool, got, tc.expect)
			}
		})
	}
}

// TestGetToolSchemas_RespectsPerServerAllowlist is the load-bearing test: a
// server advertising hundreds of tools must publish only the allowlisted ones,
// because every schema is re-sent on every request.
func TestGetToolSchemas_RespectsPerServerAllowlist(t *testing.T) {
	tr := &toolListTransport{tools: []MCPTool{
		{Name: "get_symbol", Description: "d1"},
		{Name: "analyze", Description: "d2"},
		{Name: "find_usages", Description: "d3"},
	}}
	r := connectedRegistry(t, map[string]transport.Transport{"gortex": tr})
	c, _ := r.GetClient("gortex")
	c.tools = tr.tools

	// No filter first: all three are published.
	if got := len(r.GetToolSchemas()); got != 3 {
		t.Fatalf("unfiltered schemas = %d, want 3", got)
	}

	r.mu.Lock()
	cfg := r.configs["gortex"]
	cfg.Tools = []string{"get_symbol", "find_usages"}
	r.configs["gortex"] = cfg
	r.mu.Unlock()

	schemas := r.GetToolSchemas()
	if len(schemas) != 2 {
		names := make([]string, len(schemas))
		for i, s := range schemas {
			names[i] = s.Name
		}
		t.Fatalf("filtered schemas = %v, want 2", names)
	}
	for _, s := range schemas {
		if !strings.HasPrefix(s.Name, "mcp__gortex__") {
			t.Errorf("unexpected schema name %q", s.Name)
		}
		if strings.Contains(s.Name, "analyze") {
			t.Errorf("analyze should be filtered out, got %q", s.Name)
		}
	}

	// The allowlist must survive a config round-trip through disk.
	loader := NewConfigLoaderForTest(t.TempDir())
	if err := loader.SaveServer("gortex", cfg, ScopeUser); err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	loaded, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if got := loaded["gortex"].Tools; len(got) != 2 {
		t.Errorf("persisted allowlist = %v, want 2 entries", got)
	}
}

// TestGetToolSchemas_RespectsPerServerDenylist covers the denylist path and
// its interaction with the allowlist.
func TestGetToolSchemas_RespectsPerServerDenylist(t *testing.T) {
	tr := &toolListTransport{tools: []MCPTool{
		{Name: "get_symbol"}, {Name: "analyze"},
	}}
	r := connectedRegistry(t, map[string]transport.Transport{"gortex": tr})
	c, _ := r.GetClient("gortex")
	c.tools = tr.tools

	r.mu.Lock()
	cfg := r.configs["gortex"]
	cfg.DisabledTools = []string{"analyze"}
	r.configs["gortex"] = cfg
	r.mu.Unlock()

	schemas := r.GetToolSchemas()
	if len(schemas) != 1 || !strings.Contains(schemas[0].Name, "get_symbol") {
		names := make([]string, len(schemas))
		for i, s := range schemas {
			names[i] = s.Name
		}
		t.Fatalf("denylist schemas = %v, want only get_symbol", names)
	}
}

// TestCallTool_RejectsFilteredTool closes the loop: a tool hidden from the
// model must also be refused at the call boundary, so a stale or forged name
// cannot reach the server.
func TestCallTool_RejectsFilteredTool(t *testing.T) {
	tr := &toolListTransport{tools: []MCPTool{{Name: "get_symbol"}, {Name: "analyze"}}}
	r := connectedRegistry(t, map[string]transport.Transport{"gortex": tr})
	c, _ := r.GetClient("gortex")
	c.tools = tr.tools

	r.mu.Lock()
	cfg := r.configs["gortex"]
	cfg.Tools = []string{"get_symbol"}
	r.configs["gortex"] = cfg
	r.mu.Unlock()

	if _, err := r.CallTool(context.Background(), "mcp__gortex__get_symbol", nil); err != nil {
		t.Errorf("allowlisted tool should be callable, got %v", err)
	}
	_, err := r.CallTool(context.Background(), "mcp__gortex__analyze", nil)
	if err == nil {
		t.Fatal("a filtered tool must not be callable")
	}
	if !strings.Contains(err.Error(), "analyze") {
		t.Errorf("filtered-call error should name the tool, got %v", err)
	}
}
