package testrunner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTestRunnerTool(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a minimal go module with a passing test
	goMod := "module example.com/testmod\n\ngo 1.22\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	testCode := `package testmod

import "testing"

func TestSimple(t *testing.T) {
    if 1+1 != 2 {
        t.Fatal("math broke")
    }
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "simple_test.go"), []byte(testCode), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := &TestRunnerTool{}

	t.Run("auto detect go and pass", func(t *testing.T) {
		res := runner.Execute(context.Background(), map[string]any{}, tmpDir)

		if !res.Success {
			t.Fatalf("expected test run to succeed, got error: %s\noutput: %s", res.Error, res.Output)
		}
		if !strings.Contains(res.Output, "PASS") && !strings.Contains(res.Output, "ok") {
			t.Errorf("expected output to mention PASS/ok, got: %s", res.Output)
		}
	})

	t.Run("filter by run name", func(t *testing.T) {
		res := runner.Execute(context.Background(), map[string]any{
			"run": "TestSimple",
		}, tmpDir)

		if !res.Success {
			t.Fatalf("expected test run to succeed, got: %s", res.Error)
		}
	})
}
