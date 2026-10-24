package testrunner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconTest = "🧪"

type TestRunnerTool struct{}

func (t *TestRunnerTool) Name() string { return "TestRunner" }
func (t *TestRunnerTool) Description() string {
	return "Run project tests with structured test result output"
}
func (t *TestRunnerTool) Icon() string { return IconTest }

func (t *TestRunnerTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "TestRunner",
		Description: `Execute project tests with auto-detection for Go (go test), Node.js (npm/pnpm/yarn test), and Python (pytest).
Returns structured test results with failure diagnostics and timing.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"package": map[string]any{
					"type":        "string",
					"description": "Optional package or path filter (e.g. './internal/tool/fs/...' or 'tests/unit'). Defaults to all tests.",
				},
				"run": map[string]any{
					"type":        "string",
					"description": "Optional test name filter / regex (passed to -run for Go, -k for pytest).",
				},
				"framework": map[string]any{
					"type":        "string",
					"enum":        []string{"auto", "go", "npm", "pnpm", "yarn", "pytest"},
					"description": "Test runner framework. Defaults to 'auto' detection.",
				},
				"verbose": map[string]any{
					"type":        "boolean",
					"description": "Run in verbose mode (default: false).",
				},
			},
		},
	}
}

func detectFramework(cwd string) string {
	if _, err := os.Stat(filepath.Join(cwd, "go.mod")); err == nil {
		return "go"
	}
	if _, err := os.Stat(filepath.Join(cwd, "pnpm-lock.yaml")); err == nil {
		return "pnpm"
	}
	if _, err := os.Stat(filepath.Join(cwd, "yarn.lock")); err == nil {
		return "yarn"
	}
	if _, err := os.Stat(filepath.Join(cwd, "package.json")); err == nil {
		return "npm"
	}
	if _, err := os.Stat(filepath.Join(cwd, "pytest.ini")); err == nil {
		return "pytest"
	}
	if _, err := os.Stat(filepath.Join(cwd, "pyproject.toml")); err == nil {
		return "pytest"
	}
	return "go" // default fallback
}

func (t *TestRunnerTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	framework := strings.ToLower(tool.GetString(params, "framework"))
	if framework == "" || framework == "auto" {
		framework = detectFramework(cwd)
	}

	pkg := tool.GetString(params, "package")
	runFilter := tool.GetString(params, "run")
	verbose := tool.GetBool(params, "verbose")

	var bin string
	var args []string

	switch framework {
	case "go":
		bin = "go"
		args = []string{"test"}
		if verbose {
			args = append(args, "-v")
		}
		if runFilter != "" {
			args = append(args, "-run", runFilter)
		}
		if pkg != "" {
			args = append(args, pkg)
		} else {
			args = append(args, "./...")
		}

	case "npm", "pnpm", "yarn":
		bin = framework
		args = []string{"test"}
		if runFilter != "" {
			args = append(args, "--", "-t", runFilter)
		}

	case "pytest":
		bin = "pytest"
		if verbose {
			args = append(args, "-v")
		}
		if runFilter != "" {
			args = append(args, "-k", runFilter)
		}
		if pkg != "" {
			args = append(args, pkg)
		}

	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("unsupported test framework: %s", framework))
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	if cwd != "" {
		cmd.Dir = cwd
	}

	// Supply GOCACHE if running go test in temp or shared directories
	if bin == "go" && os.Getenv("GOCACHE") == "" {
		cmd.Env = append(os.Environ(), "GOCACHE=/tmp/gocache")
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	duration := time.Since(start)

	combinedOutput := stdout.String()
	if stderr.Len() > 0 {
		if combinedOutput != "" {
			combinedOutput += "\n"
		}
		combinedOutput += stderr.String()
	}
	combinedOutput = strings.TrimSpace(combinedOutput)

	success := err == nil
	subtitle := fmt.Sprintf("%s (%s)", framework, duration.Round(time.Millisecond))
	if success {
		subtitle = "PASS: " + subtitle
	} else {
		subtitle = "FAIL: " + subtitle
	}

	res := toolresult.ToolResult{
		Success: success,
		Output:  combinedOutput,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     t.Icon(),
			Subtitle: subtitle,
			Duration: duration,
		},
	}
	if !success {
		res.Error = fmt.Sprintf("Tests failed: %s test command exited with error: %v", framework, err)
	}

	return res
}

func init() {
	tool.Register(&TestRunnerTool{})
}
