package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

func TestMultiWriteCreatesFilesAndRejectsSix(t *testing.T) {
	cwd := t.TempDir()
	files := []any{
		map[string]any{"file_path": "one.txt", "content": "one\n"},
		map[string]any{"file_path": "two.txt", "content": "two\n"},
	}
	result := (&MultiWriteTool{}).ExecuteApproved(context.Background(), map[string]any{"files": files}, cwd)
	if !result.Success {
		t.Fatalf("MultiWrite failed: %s", result.Error)
	}
	if _, ok := result.Details.(toolresult.MultiFileChangeDetails); !ok {
		t.Fatalf("details type = %T, want MultiFileChangeDetails", result.Details)
	}
	for _, name := range []string{"one.txt", "two.txt"} {
		if _, err := os.Stat(filepath.Join(cwd, name)); err != nil {
			t.Fatalf("file %s not created: %v", name, err)
		}
	}
	tooMany := make([]any, 6)
	for i := range tooMany {
		tooMany[i] = map[string]any{"file_path": filepath.Join(cwd, fmt.Sprintf("%d.txt", i)), "content": "x"}
	}
	result = (&MultiWriteTool{}).ExecuteApproved(context.Background(), map[string]any{"files": tooMany}, cwd)
	if result.Success || !strings.Contains(result.Error, "5") {
		t.Fatalf("expected max-5 validation error, got %+v", result)
	}
}

func TestMultiEditAppliesDistinctMatchesFromOriginalContent(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, "code.txt")
	original := "alpha\nbeta\ngamma\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	readForEdit(t, path, cwd)

	params := map[string]any{"edits": []any{
		map[string]any{"file_path": "code.txt", "old_string": "alpha", "new_string": "A"},
		map[string]any{"file_path": "code.txt", "old_string": "gamma", "new_string": "G"},
	}}
	got := (&MultiEditTool{}).ExecuteApproved(context.Background(), params, cwd)
	if !got.Success {
		t.Fatalf("MultiEdit failed: %s", got.Error)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "A\nbeta\nG\n" {
		t.Fatalf("content=%q", content)
	}
}

func TestMultiEditValidationFailureLeavesAllFilesUnchanged(t *testing.T) {
	cwd := t.TempDir()
	first, second := filepath.Join(cwd, "first.txt"), filepath.Join(cwd, "second.txt")
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, []byte("same\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		readForEdit(t, p, cwd)
	}
	result := (&MultiEditTool{}).ExecuteApproved(context.Background(), map[string]any{"edits": []any{
		map[string]any{"file_path": "first.txt", "old_string": "same", "new_string": "ONE"},
		map[string]any{"file_path": "second.txt", "old_string": "absent", "new_string": "TWO"},
	}}, cwd)
	if result.Success {
		t.Fatal("expected validation failure")
	}
	for _, p := range []string{first, second} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != "same\n" {
			t.Fatalf("validation failure modified %s: %q", p, b)
		}
	}
}

func TestMultiEditRejectsOverlappingOriginalMatches(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, "overlap.txt")
	if err := os.WriteFile(path, []byte("abcde\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	readForEdit(t, path, cwd)
	result := (&MultiEditTool{}).ExecuteApproved(context.Background(), map[string]any{"edits": []any{
		map[string]any{"file_path": "overlap.txt", "old_string": "abc", "new_string": "ABC"},
		map[string]any{"file_path": "overlap.txt", "old_string": "bcd", "new_string": "BCD"},
	}}, cwd)
	if result.Success || !strings.Contains(result.Error, "overlap") {
		t.Fatalf("expected overlap error, got %+v", result)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "abcde\n" {
		t.Fatalf("overlap changed file: %q", b)
	}
}

func TestMultiEditRequiresPermission(t *testing.T) {
	tool := &MultiEditTool{}
	if !tool.RequiresPermission() {
		t.Fatal("MultiEdit must require approval")
	}
	if _, ok := any(tool).(interface {
		PreparePermission(context.Context, map[string]any, string) (*perm.PermissionRequest, error)
	}); !ok {
		t.Fatal("MultiEdit missing permission preparation")
	}
}

func TestMultiEditRejectsMoreThanTwentyOperations(t *testing.T) {
	edits := make([]any, 21)
	for i := range edits {
		edits[i] = map[string]any{"file_path": "x", "old_string": "a", "new_string": "b"}
	}
	result := (&MultiEditTool{}).ExecuteApproved(context.Background(), map[string]any{"edits": edits}, t.TempDir())
	if result.Success || !strings.Contains(result.Error, "20") {
		t.Fatalf("expected 20-operation limit, got %+v", result)
	}
}
