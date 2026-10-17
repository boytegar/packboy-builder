package eval_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boytegar/packboy-builder/internal/tool/eval"
	_ "github.com/boytegar/packboy-builder/internal/tool/fs" // register Read, Write, Bash
)

func TestEvalTool_PythonCalculation(t *testing.T) {
	tl := &eval.EvalTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	res := tl.Execute(ctx, map[string]any{
		"code": "print(40 + 2)",
		"lang": "python",
	}, cwd)

	if !res.Success {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if strings.TrimSpace(res.Output) != "42" {
		t.Errorf("expected '42', got: %q", res.Output)
	}
}

func TestEvalTool_NodeExecution(t *testing.T) {
	tl := &eval.EvalTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	res := tl.Execute(ctx, map[string]any{
		"code": "console.log('node-' + (100 * 2));",
		"lang": "javascript",
	}, cwd)

	if !res.Success {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if strings.TrimSpace(res.Output) != "node-200" {
		t.Errorf("expected 'node-200', got: %q", res.Output)
	}
}

func TestEvalTool_PythonToolCallback(t *testing.T) {
	tl := &eval.EvalTool{}
	ctx := context.Background()
	tmp := t.TempDir()
	sampleFile := filepath.Join(tmp, "hello.txt")
	if err := os.WriteFile(sampleFile, []byte("san-ipc-works"), 0644); err != nil {
		t.Fatal(err)
	}

	code := `
res = san.call("Read", {"file_path": "` + sampleFile + `"})
print("read_content:" + res.get("output", ""))
`
	res := tl.Execute(ctx, map[string]any{
		"code": code,
		"lang": "python",
	}, tmp)

	if !res.Success {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if !strings.Contains(res.Output, "san-ipc-works") {
		t.Errorf("expected 'san-ipc-works' in output, got: %s", res.Output)
	}
}

func TestEvalTool_Timeout(t *testing.T) {
	tl := &eval.EvalTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	start := time.Now()
	res := tl.Execute(ctx, map[string]any{
		"code":    "import time; time.sleep(10)",
		"lang":    "python",
		"timeout": 1,
	}, cwd)

	if res.Success {
		t.Fatalf("expected timeout error, but got success: %s", res.Output)
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("timeout took too long: %v", time.Since(start))
	}
}
