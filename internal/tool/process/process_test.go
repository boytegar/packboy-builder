package process_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/boytegar/packboy-builder/internal/task"
	"github.com/boytegar/packboy-builder/internal/tool/process"
)

func TestProcessTool_Lifecycle(t *testing.T) {
	task.ResetDefaultTracker()
	tl := &process.ProcessTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	// 1. Start a background process
	startRes := tl.Execute(ctx, map[string]any{
		"action":      "start",
		"command":     "echo 'server started'; sleep 0.5; echo 'ready'",
		"description": "test dev server",
	}, cwd)

	if !startRes.Success {
		t.Fatalf("start failed: %s", startRes.Error)
	}

	taskID := ""
	for _, line := range strings.Split(startRes.Output, "\n") {
		if strings.HasPrefix(line, "ID:") {
			taskID = strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
		}
	}
	if taskID == "" {
		t.Fatalf("could not find task ID in output: %s", startRes.Output)
	}

	// 2. List processes
	listRes := tl.Execute(ctx, map[string]any{
		"action": "list",
	}, cwd)
	if !listRes.Success {
		t.Fatalf("list failed: %s", listRes.Error)
	}
	if !strings.Contains(listRes.Output, taskID) {
		t.Errorf("list output does not contain task %s: %s", taskID, listRes.Output)
	}

	// 3. Poll process output
	time.Sleep(100 * time.Millisecond)
	pollRes := tl.Execute(ctx, map[string]any{
		"action": "poll",
		"id":     taskID,
	}, cwd)
	if !pollRes.Success {
		t.Fatalf("poll failed: %s", pollRes.Error)
	}
	if !strings.Contains(pollRes.Output, "server started") {
		t.Errorf("expected 'server started' in poll output, got: %s", pollRes.Output)
	}

	// 4. Wait for completion
	waitRes := tl.Execute(ctx, map[string]any{
		"action":  "wait",
		"id":      taskID,
		"timeout": 5,
	}, cwd)
	if !waitRes.Success {
		t.Fatalf("wait failed: %s", waitRes.Error)
	}
	if !strings.Contains(waitRes.Output, "ready") {
		t.Errorf("expected 'ready' in wait output, got: %s", waitRes.Output)
	}

	// 5. Start another process to test kill
	start2 := tl.Execute(ctx, map[string]any{
		"action":  "start",
		"command": "sleep 30",
	}, cwd)
	if !start2.Success {
		t.Fatalf("start2 failed: %s", start2.Error)
	}
	taskID2 := ""
	for _, line := range strings.Split(start2.Output, "\n") {
		if strings.HasPrefix(line, "ID:") {
			taskID2 = strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
		}
	}

	killRes := tl.Execute(ctx, map[string]any{
		"action": "kill",
		"id":     taskID2,
	}, cwd)
	if !killRes.Success {
		t.Fatalf("kill failed: %s", killRes.Error)
	}
	if !strings.Contains(killRes.Output, "terminated") && !strings.Contains(killRes.Output, "killed") {
		t.Errorf("expected killed/terminated in kill output, got: %s", killRes.Output)
	}
}
