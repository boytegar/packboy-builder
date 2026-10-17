package astedit_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool/astedit"
)

func TestASTEdit_GoExpressionReplacement(t *testing.T) {
	tmp := t.TempDir()
	goFile := filepath.Join(tmp, "main.go")
	src := `package main

import "fmt"

func main() {
	fmt.Println("hello world")
}
`
	if err := os.WriteFile(goFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	tl := &astedit.ASTEditTool{}
	res := tl.Execute(context.Background(), map[string]any{
		"files":   goFile,
		"pattern": `fmt.Println($MSG)`,
		"rewrite": `log.Println($MSG)`,
	}, tmp)

	if !res.Success {
		t.Fatalf("expected success, got: %s", res.Error)
	}

	updated, err := os.ReadFile(goFile)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(updated), `log.Println("hello world")`) {
		t.Errorf("expected updated content to contain log.Println, got:\n%s", string(updated))
	}
}

func TestASTEdit_GoFuncReplacement(t *testing.T) {
	tmp := t.TempDir()
	goFile := filepath.Join(tmp, "calc.go")
	src := `package calc

func Add(a, b int) int {
	return 0
}
`
	if err := os.WriteFile(goFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	tl := &astedit.ASTEditTool{}
	res := tl.Execute(context.Background(), map[string]any{
		"files":   goFile,
		"pattern": `func Add($A, $B int) int`,
		"rewrite": `func Add(a, b int) int {
	return a + b
}`,
	}, tmp)

	if !res.Success {
		t.Fatalf("expected success, got: %s", res.Error)
	}

	updated, err := os.ReadFile(goFile)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(updated), "return a + b") {
		t.Errorf("expected updated content to contain return a + b, got:\n%s", string(updated))
	}
}
