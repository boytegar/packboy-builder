package security_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool/security"
)

func TestSecretScanTool_Execute(t *testing.T) {
	tmp := t.TempDir()
	dirtyFile := filepath.Join(tmp, "key.env")
	if err := os.WriteFile(dirtyFile, []byte("OPENAI_KEY=sk-proj-1234567890abcdef1234567890\n"), 0644); err != nil {
		t.Fatal(err)
	}

	tl := &security.SecretScanTool{}

	// Test 1: Scan with content directly
	res := tl.Execute(context.Background(), map[string]any{
		"content": "AWS_KEY=AKIAIOSFODNN7EXAMPLE",
	}, tmp)

	if !res.Success {
		t.Fatalf("expected success, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "AWS Access Key") {
		t.Errorf("expected output to contain 'AWS Access Key', got: %s", res.Output)
	}

	// Test 2: Scan with path
	res2 := tl.Execute(context.Background(), map[string]any{
		"path": dirtyFile,
	}, tmp)

	if !res2.Success {
		t.Fatalf("expected success, got error: %s", res2.Error)
	}
	if !strings.Contains(res2.Output, "API Secret Key") {
		t.Errorf("expected output to contain 'API Secret Key', got: %s", res2.Output)
	}

	// Test 3: Scan clean content
	res3 := tl.Execute(context.Background(), map[string]any{
		"content": "package main\nfunc Run() {}",
	}, tmp)

	if !res3.Success {
		t.Fatalf("expected success, got error: %s", res3.Error)
	}
	if !strings.Contains(res3.Output, "No secrets detected") {
		t.Errorf("expected 'No secrets detected', got: %s", res3.Output)
	}
}
