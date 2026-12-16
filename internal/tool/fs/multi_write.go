package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/secret"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const maxMultiWriteFiles = 5

type MultiWriteTool struct{}
type writeSnapshot struct {
	path, original, content string
	mode                    os.FileMode
	isNew                   bool
}

func (*MultiWriteTool) Name() string             { return tool.ToolMultiWrite }
func (*MultiWriteTool) Description() string      { return "Write up to five files in one approved batch" }
func (*MultiWriteTool) Icon() string             { return IconWrite }
func (*MultiWriteTool) RequiresPermission() bool { return true }
func (t *MultiWriteTool) Schema() core.ToolSchema {
	return core.ToolSchema{Name: t.Name(), Description: "Creates or overwrites up to 5 files after validating the whole batch.", Parameters: map[string]any{
		"type": "object", "properties": map[string]any{"files": map[string]any{"type": "array", "minItems": 1, "maxItems": maxMultiWriteFiles, "items": map[string]any{"type": "object", "properties": map[string]any{"file_path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"}}, "required": []string{"file_path", "content"}}}}, "required": []string{"files"},
	}}
}

func (t *MultiWriteTool) validate(params map[string]any, cwd string) ([]writeSnapshot, error) {
	raw, ok := params["files"].([]any)
	if !ok {
		return nil, fmt.Errorf("files must be an array")
	}
	if len(raw) == 0 || len(raw) > maxMultiWriteFiles {
		return nil, fmt.Errorf("files must contain 1 to %d files", maxMultiWriteFiles)
	}
	files := make([]writeSnapshot, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("files[%d] must be an object", i)
		}
		p, pok := m["file_path"].(string)
		content, cok := m["content"].(string)
		if !pok || strings.TrimSpace(p) == "" || !cok {
			return nil, fmt.Errorf("files[%d] requires file_path and content", i)
		}
		p = filepath.Clean(resolveEditPath(p, cwd))
		if seen[p] {
			return nil, fmt.Errorf("duplicate file_path: %s", p)
		}
		seen[p] = true
		info, err := os.Stat(p)
		isNew := os.IsNotExist(err)
		if err != nil && !isNew {
			return nil, fmt.Errorf("stat %s: %w", p, err)
		}
		var original string
		mode := os.FileMode(0o644)
		if !isNew {
			if err := requireCurrentView(p); err != nil {
				return nil, err
			}
			b, e := os.ReadFile(p)
			if e != nil {
				return nil, fmt.Errorf("read %s: %w", p, e)
			}
			original = string(b)
			mode = info.Mode()
		}
		if match, detected := secret.CheckContentForSecrets(content); detected {
			return nil, fmt.Errorf("BLOCKED by SecretGuard: detected potential secret (%s: %s) in %s on line %d", match.Rule, match.Masked, p, match.Line)
		}
		files = append(files, writeSnapshot{path: p, original: original, content: content, mode: mode, isNew: isNew})
	}
	return files, nil
}

func (t *MultiWriteTool) PreparePermission(_ context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	files, err := t.validate(params, cwd)
	if err != nil {
		return nil, &tool.ToolError{Message: err.Error()}
	}
	var diff strings.Builder
	for _, f := range files {
		d := perm.GenerateDiff(f.path, f.original, f.content)
		diff.WriteString(d.UnifiedDiff)
		diff.WriteByte('\n')
	}
	return &perm.PermissionRequest{ID: tool.GenerateRequestID(), ToolName: t.Name(), FilePath: files[0].path, Description: fmt.Sprintf("Write %d file(s)", len(files)), DiffMeta: &perm.DiffMetadata{UnifiedDiff: diff.String()}}, nil
}

func (t *MultiWriteTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	files, err := t.validate(params, cwd)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), err.Error())
	}
	written := make([]int, 0, len(files))
	for i, f := range files {
		if err := ensureToolParent(ctx, f.path); err != nil {
			return rollbackMultiWrite(ctx, t, files, written, fmt.Errorf("create directory for %s: %w", f.path, err), start)
		}
		if err := writeToolFile(ctx, f.path, []byte(f.content), f.mode); err != nil {
			return rollbackMultiWrite(ctx, t, files, written, fmt.Errorf("write %s: %w", f.path, err), start)
		}
		written = append(written, i)
		recordFileWritten(f.path)
	}
	var out strings.Builder
	hooks := make([]any, 0, len(files))
	details := toolresult.MultiFileChangeDetails{Files: make([]toolresult.FileChangeDetails, 0, len(files))}
	for _, f := range files {
		d := perm.GenerateDiff(f.path, f.original, f.content)
		stored, truncated := perm.CapUnifiedDiff(d.UnifiedDiff, maxStoredDiffLines)
		fmt.Fprintf(&out, "Wrote %s (%d lines)\n", f.path, strings.Count(f.content, "\n")+1)
		details.Files = append(details.Files, toolresult.FileChangeDetails{Path: f.path, IsNewFile: f.isNew, AddedLines: d.AddedCount, RemovedLines: d.RemovedCount, UnifiedDiff: stored, TruncatedDiffLines: truncated})
		kind := "create"
		var original any
		if !f.isNew {
			kind = "update"
			original = f.original
		}
		hooks = append(hooks, map[string]any{"filePath": f.path, "content": f.content, "type": kind, "originalFile": original})
	}
	return toolresult.ToolResult{Success: true, Output: out.String(), Details: details, HookResponse: map[string]any{"files": hooks}, Metadata: toolresult.ResultMetadata{Title: t.Name(), Icon: t.Icon(), Duration: time.Since(start)}}
}

func rollbackMultiWrite(ctx context.Context, t *MultiWriteTool, files []writeSnapshot, written []int, cause error, start time.Time) toolresult.ToolResult {
	var report strings.Builder
	fmt.Fprintf(&report, "%v\n", cause)
	for j := len(written) - 1; j >= 0; j-- {
		f := files[written[j]]
		var err error
		if f.isNew {
			err = removeToolFile(ctx, f.path)
		} else {
			err = writeToolFile(ctx, f.path, []byte(f.original), f.mode)
		}
		if err != nil {
			fmt.Fprintf(&report, "rollback %s failed: %v\n", f.path, err)
		} else {
			recordFileWritten(f.path)
		}
	}
	return toolresult.ToolResult{Success: false, Error: report.String(), Output: report.String(), Metadata: toolresult.ResultMetadata{Title: t.Name(), Icon: t.Icon(), Duration: time.Since(start)}}
}
func (t *MultiWriteTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return t.ExecuteApproved(ctx, params, cwd)
}
func init() { tool.Register(&MultiWriteTool{}) }
