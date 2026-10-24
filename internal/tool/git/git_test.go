package git

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestGitTool(t *testing.T) {
	// Verify git executable is present
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed, skipping test")
	}

	git := &GitTool{}

	t.Run("git status", func(t *testing.T) {
		res := git.Execute(context.Background(), map[string]any{
			"action": "status",
		}, "")

		if !res.Success {
			t.Fatalf("expected git status to succeed, got: %s", res.Error)
		}
	})

	t.Run("git log with count", func(t *testing.T) {
		res := git.Execute(context.Background(), map[string]any{
			"action":    "log",
			"max_count": 3,
		}, "")

		if !res.Success {
			t.Fatalf("expected git log to succeed, got: %s", res.Error)
		}
		lines := strings.Split(strings.TrimSpace(res.Output), "\n")
		if len(lines) == 0 {
			t.Error("expected at least 1 log line")
		}
	})

	t.Run("reject invalid / mutating action", func(t *testing.T) {
		res := git.Execute(context.Background(), map[string]any{
			"action": "commit",
		}, "")

		if res.Success {
			t.Fatal("expected mutating action 'commit' to be rejected")
		}
		if !strings.Contains(res.Error, "action must be one of: status, diff, log, show") {
			t.Errorf("unexpected error message: %s", res.Error)
		}
	})
}
