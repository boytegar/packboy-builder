package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobTool(t *testing.T) {
	tmpDir := t.TempDir()

	files := []string{
		"a.go",
		"b.txt",
		"src/sub/c.go",
		"src/sub/d.js",
		"vendor/e.go",
	}

	for _, f := range files {
		fullPath := filepath.Join(tmpDir, f)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	glob := &GlobTool{}

	t.Run("match all go files with doublestar", func(t *testing.T) {
		res := glob.Execute(context.Background(), map[string]any{
			"pattern": "**/*.go",
			"path":    tmpDir,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got: %s", res.Error)
		}
		if !strings.Contains(res.Output, "a.go") {
			t.Errorf("expected a.go in output: %s", res.Output)
		}
		if !strings.Contains(res.Output, "src/sub/c.go") {
			t.Errorf("expected src/sub/c.go in output: %s", res.Output)
		}
		if strings.Contains(res.Output, "b.txt") {
			t.Errorf("b.txt should not match **/*.go: %s", res.Output)
		}
	})

	t.Run("simple extension match", func(t *testing.T) {
		res := glob.Execute(context.Background(), map[string]any{
			"pattern": "*.txt",
			"path":    tmpDir,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got: %s", res.Error)
		}
		if !strings.Contains(res.Output, "b.txt") {
			t.Errorf("expected b.txt in output: %s", res.Output)
		}
		if strings.Contains(res.Output, "a.go") {
			t.Errorf("a.go should not match *.txt: %s", res.Output)
		}
	})

	t.Run("no matches found", func(t *testing.T) {
		res := glob.Execute(context.Background(), map[string]any{
			"pattern": "*.nonexistent",
			"path":    tmpDir,
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected success, got: %s", res.Error)
		}
		if !strings.Contains(res.Output, "No files found") {
			t.Errorf("expected 'No files found', got: %s", res.Output)
		}
	})
}
