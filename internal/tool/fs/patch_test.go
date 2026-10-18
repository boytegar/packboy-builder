package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool"
)

func TestPatchRegistered(t *testing.T) {
	tl, ok := tool.Get("Patch")
	if !ok {
		t.Fatal("Patch not registered")
	}
	if tl.Name() != "Patch" {
		t.Errorf("expected Patch, got %s", tl.Name())
	}
	alias, ok := tool.Get("patch")
	if !ok {
		t.Fatal("patch alias not registered")
	}
	if alias.Name() != "Patch" {
		t.Errorf("expected alias to resolve to Patch, got %s", alias.Name())
	}
}

func TestPatchExecuteSuccess(t *testing.T) {
	tmpDir := t.TempDir()
	f := filepath.Join(tmpDir, "file.txt")
	if err := os.WriteFile(f, []byte("hello world\ngoodbye world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tl, _ := tool.Get("Patch")
	res := tl.Execute(context.Background(), map[string]any{
		"path":       "file.txt",
		"old_string": "goodbye world",
		"new_string": "hello again",
	}, tmpDir)

	if !res.Success {
		t.Fatalf("expected success, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "Patched") {
		t.Errorf("expected output to mention Patched, got: %s", res.Output)
	}

	content, _ := os.ReadFile(f)
	if string(content) != "hello world\nhello again\n" {
		t.Fatalf("unexpected content: %q", string(content))
	}
}

func TestPatchExecuteNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	f := filepath.Join(tmpDir, "file.txt")
	_ = os.WriteFile(f, []byte("foo bar"), 0o644)

	tl, _ := tool.Get("Patch")
	res := tl.Execute(context.Background(), map[string]any{
		"path":       "file.txt",
		"old_string": "baz",
		"new_string": "qux",
	}, tmpDir)

	if res.Success {
		t.Fatal("expected error when old_string not found")
	}
	if !strings.Contains(res.Error, "old_string not found") {
		t.Errorf("unexpected error message: %s", res.Error)
	}
}

func TestPatchExecuteDuplicateMatch(t *testing.T) {
	tmpDir := t.TempDir()
	f := filepath.Join(tmpDir, "file.txt")
	_ = os.WriteFile(f, []byte("repeat\nrepeat\n"), 0o644)

	tl, _ := tool.Get("Patch")
	res := tl.Execute(context.Background(), map[string]any{
		"path":       "file.txt",
		"old_string": "repeat",
		"new_string": "once",
	}, tmpDir)

	if res.Success {
		t.Fatal("expected error on duplicate match")
	}
	if !strings.Contains(res.Error, "appears 2 times") {
		t.Errorf("unexpected error message: %s", res.Error)
	}
}
