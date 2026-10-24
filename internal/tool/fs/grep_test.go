package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrepTool(t *testing.T) {
	tmpDir := t.TempDir()

	file1 := filepath.Join(tmpDir, "hello.txt")
	content1 := "Hello World\nGolang is awesome\nAnother line here\n"
	if err := os.WriteFile(file1, []byte(content1), 0o644); err != nil {
		t.Fatal(err)
	}

	file2 := filepath.Join(tmpDir, "sub", "test.go")
	if err := os.MkdirAll(filepath.Dir(file2), 0o755); err != nil {
		t.Fatal(err)
	}
	content2 := "package main\n\nfunc Hello() string {\n    return \"Hello\"\n}\n"
	if err := os.WriteFile(file2, []byte(content2), 0o644); err != nil {
		t.Fatal(err)
	}

	grep := &GrepTool{}

	t.Run("basic search case-insensitive", func(t *testing.T) {
		res := grep.Execute(context.Background(), map[string]any{
			"pattern": "hello",
			"path":    tmpDir,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got error: %s", res.Error)
		}
		if !strings.Contains(res.Output, "hello.txt:1:Hello World") {
			t.Errorf("output missing match in hello.txt: %s", res.Output)
		}
		if !strings.Contains(res.Output, "sub/test.go:3:func Hello() string {") {
			t.Errorf("output missing match in sub/test.go: %s", res.Output)
		}
	})

	t.Run("case sensitive", func(t *testing.T) {
		res := grep.Execute(context.Background(), map[string]any{
			"pattern":        "Hello",
			"path":           tmpDir,
			"case_sensitive": true,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got error: %s", res.Error)
		}
		if !strings.Contains(res.Output, "Hello World") {
			t.Errorf("expected match with 'Hello', got: %s", res.Output)
		}
	})

	t.Run("file pattern filter", func(t *testing.T) {
		res := grep.Execute(context.Background(), map[string]any{
			"pattern":      "Hello",
			"path":         tmpDir,
			"file_pattern": "*.go",
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got error: %s", res.Error)
		}
		if strings.Contains(res.Output, "hello.txt") {
			t.Errorf("hello.txt should be excluded by *.go pattern: %s", res.Output)
		}
		if !strings.Contains(res.Output, "sub/test.go") {
			t.Errorf("sub/test.go should match: %s", res.Output)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		res := grep.Execute(context.Background(), map[string]any{
			"pattern": "nonexistent_pattern_12345",
			"path":    tmpDir,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success with no matches message, got: %s", res.Error)
		}
		if !strings.Contains(res.Output, "No matches found") {
			t.Errorf("expected 'No matches found', got: %s", res.Output)
		}
	})
}
