package process

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/proc"
	"github.com/boytegar/packboy-builder/internal/task"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconProcess = "⚙️"

func init() {
	tool.Register(&ProcessTool{})
}

type ProcessTool struct{}

func (t *ProcessTool) Name() string { return tool.ToolProcess }

func (t *ProcessTool) Description() string {
	return "Manage background processes and dev servers. Actions: start, list, poll, kill, wait."
}

func (t *ProcessTool) Icon() string { return IconProcess }

func (t *ProcessTool) RequiresPermission() bool { return true }

func (t *ProcessTool) PreparePermission(ctx context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	action := tool.GetString(params, "action")
	description := fmt.Sprintf("Process %s", action)
	if action == "start" {
		command := tool.GetString(params, "command")
		description = fmt.Sprintf("Start background process: %s", command)
	} else if action == "kill" {
		id := tool.GetString(params, "id")
		description = fmt.Sprintf("Kill background process: %s", id)
	}
	return &perm.PermissionRequest{
		ID:          tool.GenerateRequestID(),
		ToolName:    t.Name(),
		Description: description,
	}, nil
}

func (t *ProcessTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return t.Execute(ctx, params, cwd)
}

func (t *ProcessTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"start", "list", "poll", "kill", "wait"},
					"description": "Action to perform: start (launch background command), list (list processes), poll (get latest output), kill (terminate process), wait (block until process finishes).",
				},
				"command": map[string]any{
					"type":        "string",
					"description": "Shell command to run (required for 'start').",
				},
				"id": map[string]any{
					"type":        "string",
					"description": "Process ID (required for 'poll', 'kill', and 'wait').",
				},
				"description": map[string]any{
					"type":        "string",
					"description": "Optional human-readable description for 'start'.",
				},
				"lines": map[string]any{
					"type":        "integer",
					"description": "Number of trailing output lines to return for 'poll' (default: 50, 0 for all).",
				},
				"timeout": map[string]any{
					"type":        "integer",
					"description": "Max seconds to wait for 'wait' (default: 30).",
				},
			},
			"required": []string{"action"},
		},
	}
}

func (t *ProcessTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	action := tool.GetString(params, "action")
	switch action {
	case "start":
		cmdStr := tool.GetString(params, "command")
		desc := tool.GetString(params, "description")
		return startProcess(ctx, cmdStr, desc, cwd)

	case "list":
		return listProcesses()

	case "poll":
		id := tool.GetString(params, "id")
		lines := tool.GetInt(params, "lines", 50)
		return pollProcess(id, lines)

	case "kill":
		id := tool.GetString(params, "id")
		return killProcess(id)

	case "wait":
		id := tool.GetString(params, "id")
		timeoutSec := tool.GetInt(params, "timeout", 30)
		return waitProcess(id, timeoutSec)

	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("unknown action %q (supported: start, list, poll, kill, wait)", action))
	}
}

func startProcess(ctx context.Context, command, description, cwd string) toolresult.ToolResult {
	if strings.TrimSpace(command) == "" {
		return toolresult.NewErrorResult(tool.ToolProcess, "command is required for action: start")
	}

	taskCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(taskCtx, "bash", "-c", command)
	cmd.Dir = cwd
	cmd.Env = os.Environ()

	proc.DetachSession(cmd)
	cmd.Cancel = func() error {
		_ = proc.TerminateGroup(cmd, syscall.SIGKILL)
		return nil
	}
	cmd.WaitDelay = 5 * time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("stdout pipe error: %v", err))
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		stdout.Close()
		cancel()
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("stderr pipe error: %v", err))
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("failed to start: %v", err))
	}

	bgTask := task.Default().CreateBashTask(cmd, command, description, cancel)

	go func() {
		defer cancel()
		buf := make([]byte, 4096)
		combined := io.MultiReader(stdout, stderr)
		for {
			n, rErr := combined.Read(buf)
			if n > 0 {
				bgTask.AppendOutput(buf[:n])
			}
			if rErr != nil {
				break
			}
		}
		waitErr := cmd.Wait()
		bgTask.MarkReaped()
		exitCode := 0
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		bgTask.Complete(exitCode, waitErr)
	}()

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Started background process.\nID: %s\nPID: %d\nCommand: %s\nUse Process(action='poll', id='%s') to check output.", bgTask.GetID(), cmd.Process.Pid, command, bgTask.GetID()),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolProcess,
			Icon:     IconProcess,
			Subtitle: fmt.Sprintf("Started %s (PID %d)", bgTask.GetID(), cmd.Process.Pid),
		},
	}
}

func listProcesses() toolresult.ToolResult {
	tasks := task.Default().List()
	if len(tasks) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  "No background processes found.",
			Metadata: toolresult.ResultMetadata{
				Title:    tool.ToolProcess,
				Icon:     IconProcess,
				Subtitle: "0 processes",
			},
		}
	}

	var sb strings.Builder
	sb.WriteString("Background processes:\n")
	for _, t := range tasks {
		info := t.GetStatus()
		dur := ""
		if !info.EndTime.IsZero() {
			dur = fmt.Sprintf(" (ran %s)", info.EndTime.Sub(info.StartTime).Round(time.Millisecond))
		} else {
			dur = fmt.Sprintf(" (running %s)", time.Since(info.StartTime).Round(time.Second))
		}
		cmdPreview := info.Command
		if len(cmdPreview) > 40 {
			cmdPreview = cmdPreview[:40] + "..."
		}
		sb.WriteString(fmt.Sprintf("- ID: %s | Status: %s | PID: %d | Cmd: %s%s\n", info.ID, info.Status, info.PID, cmdPreview, dur))
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  sb.String(),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolProcess,
			Icon:     IconProcess,
			Subtitle: fmt.Sprintf("%d process(es)", len(tasks)),
		},
	}
}

func pollProcess(id string, maxLines int) toolresult.ToolResult {
	if id == "" {
		return toolresult.NewErrorResult(tool.ToolProcess, "id is required for action: poll")
	}

	bgTask, ok := task.Default().Get(id)
	if !ok {
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("process not found: %s", id))
	}

	info := bgTask.GetStatus()
	output := bgTask.GetOutput()

	if maxLines > 0 {
		lines := strings.Split(output, "\n")
		if len(lines) > maxLines {
			lines = lines[len(lines)-maxLines:]
			output = fmt.Sprintf("... [truncated to last %d lines]\n%s", maxLines, strings.Join(lines, "\n"))
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Process ID: %s\nStatus: %s\nPID: %d\n", info.ID, info.Status, info.PID))
	if info.Status != task.StatusRunning {
		sb.WriteString(fmt.Sprintf("Exit Code: %d\n", info.ExitCode))
		if info.Error != "" {
			sb.WriteString(fmt.Sprintf("Error: %s\n", info.Error))
		}
	}
	sb.WriteString("Output:\n" + output)

	return toolresult.ToolResult{
		Success: true,
		Output:  sb.String(),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolProcess,
			Icon:     IconProcess,
			Subtitle: fmt.Sprintf("%s (%s)", id, info.Status),
		},
	}
}

func killProcess(id string) toolresult.ToolResult {
	if id == "" {
		return toolresult.NewErrorResult(tool.ToolProcess, "id is required for action: kill")
	}

	bgTask, ok := task.Default().Get(id)
	if !ok {
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("process not found: %s", id))
	}

	if !bgTask.IsRunning() {
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("Process %s is already %s.", id, bgTask.GetStatus().Status),
		}
	}

	if err := task.Default().Kill(id); err != nil {
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("failed to kill process %s: %v", id, err))
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Process %s killed/terminated successfully.", id),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolProcess,
			Icon:     IconProcess,
			Subtitle: fmt.Sprintf("Killed %s", id),
		},
	}
}

func waitProcess(id string, timeoutSec int) toolresult.ToolResult {
	if id == "" {
		return toolresult.NewErrorResult(tool.ToolProcess, "id is required for action: wait")
	}

	bgTask, ok := task.Default().Get(id)
	if !ok {
		return toolresult.NewErrorResult(tool.ToolProcess, fmt.Sprintf("process not found: %s", id))
	}

	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	completed := bgTask.WaitForCompletion(time.Duration(timeoutSec) * time.Second)
	info := bgTask.GetStatus()
	output := bgTask.GetOutput()

	var sb strings.Builder
	if completed {
		sb.WriteString(fmt.Sprintf("Process %s completed with status: %s (Exit Code: %d)\n", id, info.Status, info.ExitCode))
	} else {
		sb.WriteString(fmt.Sprintf("Wait timed out after %ds. Process %s is still %s.\n", timeoutSec, id, info.Status))
	}
	sb.WriteString("Output:\n" + output)

	return toolresult.ToolResult{
		Success: true,
		Output:  sb.String(),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolProcess,
			Icon:     IconProcess,
			Subtitle: fmt.Sprintf("%s (%s)", id, info.Status),
		},
	}
}
