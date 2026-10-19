package codegraph

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/boytegar/packboy-builder/internal/indexer"
)

func TestCodeGraphTool(t *testing.T) {
	tempDir := t.TempDir()

	goCode := `package sample

func Greet(name string) string {
	return "Hello " + name
}

func CallGreet() {
	Greet("World")
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "sample.go"), []byte(goCode), 0644); err != nil {
		t.Fatalf("failed to write sample.go: %v", err)
	}

	eng, err := indexer.NewEngine(tempDir)
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}
	defer eng.Close()
	indexer.SetDefault(eng)

	ctx := context.Background()
	if err := eng.IndexAll(ctx, nil); err != nil {
		t.Fatalf("IndexAll failed: %v", err)
	}

	tool := NewCodeGraphTool()

	// 1. Search symbols
	res := tool.Execute(ctx, map[string]any{
		"action": "search_symbols",
		"query":  "Greet",
	}, tempDir)
	if !res.Success {
		t.Fatalf("search_symbols failed: %s", res.Output)
	}

	// 2. Get callers
	resCallers := tool.Execute(ctx, map[string]any{
		"action": "get_callers",
		"symbol": "Greet",
	}, tempDir)
	if !resCallers.Success {
		t.Fatalf("get_callers failed: %s", resCallers.Output)
	}

	// 3. Search text
	resText := tool.Execute(ctx, map[string]any{
		"action": "search_text",
		"query":  "Hello",
	}, tempDir)
	if !resText.Success {
		t.Fatalf("search_text failed: %s", resText.Output)
	}
}
