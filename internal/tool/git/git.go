package git

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconGit = "🌿"

type GitTool struct{}

func (t *GitTool) Name() string { return "Git" }
func (t *GitTool) Description() string {
	return "Safe read-only Git operations (status, diff, log, show)"
}
func (t *GitTool) Icon() string { return IconGit }

func (t *GitTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "Git",
		Description: `Safe, read-only Git operations to inspect repository state: status, diff, log, and show.
Mutating operations (commit, push, checkout, branch) are strictly disabled for safety.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"minLength":   1,
					"type":        "string",
					"enum":        []string{"status", "diff", "log", "show"},
					"description": "The read-only git command to run.",
				},
				"target": map[string]any{
					"type":        "string",
					"description": "Optional file path, commit hash, or ref to inspect (for diff/show).",
				},
				"staged": map[string]any{
					"type":        "boolean",
					"description": "For diff: inspect staged changes (--cached) instead of unstaged (default: false).",
				},
				"max_count": map[string]any{
					"type":        "integer",
					"description": "For log: maximum number of commits to list (default: 10, max: 50).",
				},
			},
			"required": []string{"action"},
		},
	}
}

func (t *GitTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	action := strings.ToLower(strings.TrimSpace(tool.GetString(params, "action")))
	if action == "" {
		return toolresult.NewErrorResult(t.Name(), "action parameter is required (status, diff, log, show)")
	}

	var args []string
	switch action {
	case "status":
		args = []string{"status", "--short"}
	case "diff":
		args = []string{"diff", "--no-ext-diff", "--no-textconv"}
		if tool.GetBool(params, "staged") {
			args = append(args, "--cached")
		}
		target := tool.GetString(params, "target")
		if target != "" {
			args = append(args, "--", target)
		}
	case "log":
		maxCount := tool.GetInt(params, "max_count", 10)
		if maxCount <= 0 || maxCount > 50 {
			maxCount = 10
		}
		args = []string{"log", "-n", strconv.Itoa(maxCount), "--oneline"}
		target := tool.GetString(params, "target")
		if target != "" {
			args = append(args, "--", target)
		}
	case "show":
		args = []string{"show", "--stat", "--no-ext-diff", "--no-textconv"}
		target := tool.GetString(params, "target")
		if target != "" {
			args = append(args, target)
		}
	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("invalid action %q: action must be one of: status, diff, log, show", action))
	}

	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...)
	if cwd != "" {
		cmd.Dir = cwd
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("git %s failed: %s", action, errMsg))
	}

	output := strings.TrimRight(stdout.String(), "\n")
	if output == "" {
		output = fmt.Sprintf("git %s returned clean/empty output", action)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  output,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     t.Icon(),
			Subtitle: fmt.Sprintf("git %s (%s)", action, time.Since(start).Round(time.Millisecond)),
			Duration: time.Since(start),
		},
	}
}

func init() {
	tool.Register(&GitTool{})
}
