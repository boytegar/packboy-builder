package knowledge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool"
)

func TestSearchKnowledgeRegistered(t *testing.T) {
	tl, ok := tool.Get("SearchKnowledge")
	if !ok {
		t.Fatal("SearchKnowledge not registered in default registry")
	}
	if tl.Name() != "SearchKnowledge" {
		t.Errorf("expected SearchKnowledge, got %s", tl.Name())
	}
	alias, ok := tool.Get("search_knowledge")
	if !ok {
		t.Fatal("search_knowledge alias not registered")
	}
	if alias.Name() != "SearchKnowledge" {
		t.Errorf("expected alias to resolve to SearchKnowledge, got %s", alias.Name())
	}
}

func TestSearchKnowledgeExecution(t *testing.T) {
	tmpDir := t.TempDir()
	skillDir := filepath.Join(tmpDir, ".pcb", "skills", "test-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillContent := `---
name: test-skill
description: A mock skill for testing graph search algorithms
---

# Instructions
Use graph algorithms to traverse nodes and edges efficiently.
`
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillContent), 0o644); err != nil {
		t.Fatal(err)
	}

	tl, _ := tool.Get("SearchKnowledge")
	res := tl.Execute(context.Background(), map[string]any{"query": "graph algorithms"}, tmpDir)
	if !res.Success {
		t.Fatalf("expected success, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "test-skill") {
		t.Errorf("expected test-skill in output, got: %s", res.Output)
	}
}

func TestSearchKnowledgeMissingQuery(t *testing.T) {
	tl, _ := tool.Get("SearchKnowledge")
	res := tl.Execute(context.Background(), map[string]any{}, "")
	if res.Success {
		t.Fatal("expected error when query is missing")
	}
}
