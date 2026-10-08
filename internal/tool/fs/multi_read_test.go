package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiReadReturnsSuccessesAndPerPathErrors(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, "present.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := (&MultiReadTool{}).Execute(context.Background(), map[string]any{
		"file_paths": []any{"present.txt", "missing.txt"},
	}, cwd)
	if !result.Success {
		t.Fatalf("MultiRead failed: %s", result.Error)
	}
	if !strings.Contains(result.Output, "Files:\n- present.txt\n- missing.txt") || !strings.Contains(result.Output, "present.txt") || !strings.Contains(result.Output, "hello") || !strings.Contains(result.Output, "missing.txt") || !strings.Contains(result.Output, "file not found") {
		t.Fatalf("MultiRead output missing per-file result: %s", result.Output)
	}
}

func TestMultiReadRejectsMoreThanTwentyPaths(t *testing.T) {
	paths := make([]any, 21)
	for i := range paths {
		paths[i] = "file.txt"
	}
	result := (&MultiReadTool{}).Execute(context.Background(), map[string]any{"file_paths": paths}, t.TempDir())
	if result.Success || !strings.Contains(result.Error, "20") {
		t.Fatalf("expected 20-path limit error, got %+v", result)
	}
}
