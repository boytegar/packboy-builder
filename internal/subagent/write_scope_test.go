package subagent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/setting"
	"github.com/boytegar/packboy-builder/internal/tool"
)

func TestScopedImplementerPolicy(t *testing.T) {
	e := builtinTestExecutor()
	e.cwd = t.TempDir()
	mode := setting.ModeNormal
	e.SetParentOperationMode(func() setting.OperationMode { return mode })
	e.SetParentPermissionMode(func() PermissionMode { return PermissionBypass })
	for _, tc := range []struct {
		agent       string
		mode        string
		paths       []string
		swarm, want bool
	}{
		{"implementer", "edit", []string{"new.go"}, false, false},
		{"reviewer", "edit", []string{"new.go"}, true, false},
		{"implementer", "edit", nil, true, false},
		{"implementer", "edit", []string{"new.go"}, true, true},
	} {
		mode = setting.ModeNormal
		if tc.swarm {
			mode = setting.ModeSwarm
		}
		_, err := e.prepareRunConfig(context.Background(), tool.AgentExecRequest{Agent: tc.agent, Mode: tc.mode, WritePaths: tc.paths})
		if (err == nil) != tc.want {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	if _, err := e.prepareRun(tool.WithAgentID(context.Background(), "worker"), tool.AgentExecRequest{Agent: "explorer", Prompt: "read"}); err == nil {
		t.Fatal("nested spawn allowed")
	}
}

func TestWriteScopeInvalidPathExplainsRequirement(t *testing.T) {
	cwd := t.TempDir()
	for _, path := range []string{filepath.Join(cwd, "file.go"), "../file.go", "*.go"} {
		_, err := newWriteScope(cwd, []string{path})
		if err == nil || !strings.Contains(err.Error(), "write_paths") || !strings.Contains(err.Error(), "workspace-relative") {
			t.Errorf("path %q: got %v, want workspace-relative write_paths guidance", path, err)
		}
	}
}

func TestExecutorScopedTools(t *testing.T) {
	e := builtinTestExecutor()
	e.cwd = t.TempDir()
	e.SetParentOperationMode(func() setting.OperationMode { return setting.ModeSwarm })
	ctx := context.Background()
	run, err := e.prepareRun(ctx, tool.AgentExecRequest{Agent: "implementer", Mode: "edit", Prompt: "write", WritePaths: []string{"allowed.go"}})
	if err != nil {
		t.Fatal(err)
	}
	agent, _, cleanup, err := e.buildAgent(ctx, run, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx = tool.WithWorkspaceWriter(ctx, run.writer)
	for _, name := range []string{tool.ToolAgent, tool.ToolBash} {
		if agent.Tools().Get(name) != nil {
			t.Errorf("unexpected tool %s", name)
		}
	}
	batch := agent.Tools().Get(tool.ToolMultiWrite)
	if batch == nil {
		t.Fatal("scoped MultiWrite missing")
	}
	allowed := map[string]any{"file_path": "allowed.go", "content": "package example\n"}
	outside := map[string]any{"file_path": "outside.go", "content": "package example\n"}
	if _, err := batch.Execute(ctx, map[string]any{"files": []any{allowed, outside}}); err == nil {
		t.Fatal("mixed batch succeeded")
	}
	if _, err := os.Stat(filepath.Join(e.cwd, "allowed.go")); !os.IsNotExist(err) {
		t.Fatalf("mixed batch mutated allowed path: %v", err)
	}
	if _, err := batch.Execute(ctx, map[string]any{"files": []any{allowed}}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(e.cwd, "allowed.go")); err != nil || string(got) != allowed["content"] {
		t.Fatalf("delegated write: %q, %v", got, err)
	}
}

func TestFixedReadBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want bool
	}{
		{tool.ToolGrep, nil, true},
		{tool.ToolGit, map[string]any{"action": "diff"}, true},
		{tool.ToolGit, map[string]any{"target": "--unknown"}, false},
		{tool.ToolBash, map[string]any{"command": "git status"}, false},
		{"mcp__server__read_file", nil, false},
		{tool.ToolAgent, nil, false},
		{tool.ToolCodeGraph, map[string]any{"action": "reindex"}, false},
	} {
		if ok, reason := fixedReadPermission(context.Background(), tc.name, tc.args); ok != tc.want {
			t.Errorf("%s %+v: allowed=%v, want %v (%s)", tc.name, tc.args, ok, tc.want, reason)
		}
	}
}

func TestScopedWriteDoesNotChangeHardLinkTarget(t *testing.T) {
	cwd := t.TempDir()
	outside := filepath.Join(t.TempDir(), "original.go")
	delegated := filepath.Join(cwd, "delegated.go")
	if err := os.WriteFile(outside, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, delegated); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	s, err := newWriteScope(cwd, []string{"delegated.go"})
	if err != nil {
		t.Fatal(err)
	}
	s.dir, err = os.OpenRoot(s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.dir.Close()
	if err := s.WriteFile(delegated, []byte("updated"), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{outside: "original", delegated: "updated"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("%s: %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestWriteScopeRejectsMixedBatchAndLinks(t *testing.T) {
	cwd := t.TempDir()
	s, err := newWriteScope(cwd, []string{"allowed.go"})
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]any{"file_path": "allowed.go"}
	blocked := map[string]any{"file_path": "outside.go"}
	if ok, _ := s.permit(tool.ToolWrite, allowed); !ok {
		t.Fatal("explicit new file denied")
	}
	if ok, _ := s.permit(tool.ToolMultiEdit, map[string]any{"edits": []any{allowed, blocked}}); ok {
		t.Fatal("mixed batch allowed")
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside.go"), filepath.Join(cwd, "allowed.go")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if ok, _ := s.permit(tool.ToolWrite, allowed); ok {
		t.Fatal("link allowed")
	}
}
