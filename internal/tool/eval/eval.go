package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconEval = "⚡"

func init() {
	tool.Register(&EvalTool{})
}

type EvalTool struct{}

func (t *EvalTool) Name() string { return tool.ToolEval }

func (t *EvalTool) Description() string {
	return "Run a Python, JavaScript (Node.js), or Bash script that can call back into san tools via local IPC (san.call('ToolName', args))."
}

func (t *EvalTool) Icon() string { return IconEval }

func (t *EvalTool) RequiresPermission() bool { return true }

func (t *EvalTool) PreparePermission(ctx context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	code := tool.GetString(params, "code")
	lang := tool.GetString(params, "lang")
	if lang == "" {
		lang = "python"
	}
	return &perm.PermissionRequest{
		ID:          tool.GenerateRequestID(),
		ToolName:    t.Name(),
		Description: fmt.Sprintf("Run %s script (%d characters)", lang, len(code)),
	}, nil
}

func (t *EvalTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return t.Execute(ctx, params, cwd)
}

func (t *EvalTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"code": map[string]any{
					"type":        "string",
					"description": "Script code to execute. In Python use `san.call('ToolName', {...})` to invoke tools. In JS use `await san.call('ToolName', {...})`.",
				},
				"lang": map[string]any{
					"type":        "string",
					"enum":        []string{"python", "javascript", "bash"},
					"description": "Script language runtime ('python', 'javascript', 'bash'). Defaults to 'python'.",
				},
				"timeout": map[string]any{
					"type":        "integer",
					"description": "Timeout in seconds (default 60).",
				},
			},
			"required": []string{"code"},
		},
	}
}

func (t *EvalTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	code := tool.GetString(params, "code")
	if strings.TrimSpace(code) == "" {
		return toolresult.NewErrorResult(t.Name(), "code is required")
	}

	lang := strings.ToLower(tool.GetString(params, "lang"))
	if lang == "" {
		lang = "python"
	}
	timeoutSec := tool.GetInt(params, "timeout", 60)
	if timeoutSec <= 0 {
		timeoutSec = 60
	}

	// Start local loopback HTTP IPC server for tool callbacks
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("failed to start IPC listener: %v", err))
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/tool/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		toolName := strings.TrimPrefix(r.URL.Path, "/tool/")
		bodyBytes, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			http.Error(w, readErr.Error(), http.StatusBadRequest)
			return
		}

		args := make(map[string]any)
		if len(bodyBytes) > 0 {
			_ = json.Unmarshal(bodyBytes, &args)
		}

		res := tool.Execute(ctx, toolName, args, cwd)
		output := res.FormatForLLM()
		if output == "" && res.Output != "" {
			output = res.Output
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": res.Success,
			"output":  output,
			"error":   res.Error,
		})
	})

	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Shutdown(context.Background()) }()

	tempDir, err := os.MkdirTemp("", "san-eval-")
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("failed to create temp dir: %v", err))
	}
	defer os.RemoveAll(tempDir)

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	var cmd *exec.Cmd

	switch lang {
	case "python", "py":
		pyHelper := fmt.Sprintf(`import sys
import json
import urllib.request
import urllib.error

_PORT = %d
_BASE_URL = f"http://127.0.0.1:{_PORT}"

class _SanClient:
    def call(self, tool_name, args=None):
        if args is None:
            args = {}
        data = json.dumps(args).encode("utf-8")
        req = urllib.request.Request(
            f"{_BASE_URL}/tool/{tool_name}",
            data=data,
            headers={"Content-Type": "application/json"}
        )
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return json.loads(resp.read().decode("utf-8"))
        except Exception as e:
            return {"success": False, "error": str(e), "output": ""}

san = _SanClient()
`, port)
		helperPath := filepath.Join(tempDir, "san_tools.py")
		if err := os.WriteFile(helperPath, []byte(pyHelper), 0644); err != nil {
			return toolresult.NewErrorResult(t.Name(), err.Error())
		}

		scriptCode := fmt.Sprintf("import sys\nsys.path.insert(0, %q)\nfrom san_tools import san\n\n%s", tempDir, code)
		scriptPath := filepath.Join(tempDir, "script.py")
		if err := os.WriteFile(scriptPath, []byte(scriptCode), 0644); err != nil {
			return toolresult.NewErrorResult(t.Name(), err.Error())
		}

		pyBin := "python3"
		if _, err := exec.LookPath(pyBin); err != nil {
			pyBin = "python"
		}
		cmd = exec.CommandContext(execCtx, pyBin, scriptPath)

	case "javascript", "js", "node":
		jsHelper := fmt.Sprintf(`const http = require('http');

const PORT = %d;

class SanClient {
    async call(toolName, args = {}) {
        return new Promise((resolve) => {
            const data = JSON.stringify(args);
            const req = http.request({
                hostname: '127.0.0.1',
                port: PORT,
                path: '/tool/' + toolName,
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    'Content-Length': Buffer.byteLength(data)
                }
            }, (res) => {
                let body = '';
                res.on('data', chunk => body += chunk);
                res.on('end', () => {
                    try {
                        resolve(JSON.parse(body));
                    } catch(e) {
                        resolve({ success: false, error: e.message, output: body });
                    }
                });
            });
            req.on('error', err => resolve({ success: false, error: err.message, output: '' }));
            req.write(data);
            req.end();
        });
    }
}

globalThis.san = new SanClient();
`, port)
		helperPath := filepath.Join(tempDir, "san_tools.js")
		if err := os.WriteFile(helperPath, []byte(jsHelper), 0644); err != nil {
			return toolresult.NewErrorResult(t.Name(), err.Error())
		}

		scriptCode := fmt.Sprintf("require(%q);\n\n(async () => {\n%s\n})().catch(e => { console.error(e); process.exit(1); });", helperPath, code)
		scriptPath := filepath.Join(tempDir, "script.js")
		if err := os.WriteFile(scriptPath, []byte(scriptCode), 0644); err != nil {
			return toolresult.NewErrorResult(t.Name(), err.Error())
		}
		cmd = exec.CommandContext(execCtx, "node", scriptPath)

	case "bash", "sh":
		cmd = exec.CommandContext(execCtx, "bash", "-c", code)

	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("unsupported runtime %q (use python, javascript, or bash)", lang))
	}

	cmd.Dir = cwd
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if execCtx.Err() == context.DeadlineExceeded {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("execution timed out after %ds", timeoutSec))
	}

	fullOutput := stdout.String()
	if stderr.Len() > 0 {
		if fullOutput != "" && !strings.HasSuffix(fullOutput, "\n") {
			fullOutput += "\n"
		}
		fullOutput += stderr.String()
	}

	const maxOutput = 50000
	if len(fullOutput) > maxOutput {
		fullOutput = fullOutput[:maxOutput] + "\n... [output truncated]"
	}

	if runErr != nil {
		return toolresult.ToolResult{
			Success: false,
			Output:  fullOutput,
			Error:   fmt.Sprintf("process exited with error: %v", runErr),
			Metadata: toolresult.ResultMetadata{
				Title:    t.Name(),
				Icon:     IconEval,
				Subtitle: fmt.Sprintf("%s error", lang),
			},
		}
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fullOutput,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     IconEval,
			Subtitle: fmt.Sprintf("%s ok", lang),
		},
	}
}
