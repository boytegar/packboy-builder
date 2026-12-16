package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/secret"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const maxBatchFiles = 20

type MultiReadTool struct{}

func (*MultiReadTool) Name() string        { return "MultiRead" }
func (*MultiReadTool) Description() string { return "Read multiple files in one call" }
func (*MultiReadTool) Icon() string        { return toolresult.IconRead }
func (t *MultiReadTool) Schema() core.ToolSchema {
	return core.ToolSchema{Name: t.Name(), Description: "Reads up to 20 files. Each file reports its own read error.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"file_paths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "File paths, relative to the session working directory when not absolute."}}, "required": []string{"file_paths"}}}
}
func (t *MultiReadTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	paths, err := stringArray(params["file_paths"])
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), err.Error())
	}
	if len(paths) == 0 || len(paths) > maxBatchFiles {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("file_paths must contain 1 to %d paths", maxBatchFiles))
	}
	var output strings.Builder
	output.WriteString("Files:\n")
	for _, path := range paths {
		fmt.Fprintf(&output, "- %s\n", path)
	}
	output.WriteByte('\n')
	files := make([]any, 0, len(paths))
	allOK := true
	for _, path := range paths {
		resolved := resolveEditPath(path, cwd)
		res := (&ReadTool{}).Execute(ctx, map[string]any{"file_path": resolved}, cwd)
		fmt.Fprintf(&output, "--- %s ---\n", path)
		if !res.Success {
			allOK = false
			fmt.Fprintf(&output, "Error: %s\n", res.Error)
			continue
		}
		output.WriteString(res.FormatForLLM())
		if !strings.HasSuffix(output.String(), "\n") {
			output.WriteByte('\n')
		}
		files = append(files, map[string]any{"filePath": resolved})
	}
	return toolresult.ToolResult{Success: true, Output: output.String(), Error: func() string {
		if allOK {
			return ""
		}
		return "one or more files could not be read"
	}(), HookResponse: map[string]any{"files": files}, Metadata: toolresult.ResultMetadata{Title: t.Name(), Icon: t.Icon()}}
}

func stringArray(v any) ([]string, error) {
	items, ok := v.([]any)
	if !ok {
		if typed, typedOK := v.([]string); typedOK {
			if len(typed) == 0 {
				return nil, fmt.Errorf("file_paths must contain at least one path")
			}
			return typed, nil
		}
		return nil, fmt.Errorf("file_paths must be an array of strings")
	}
	paths := make([]string, 0, len(items))
	for i, item := range items {
		path, ok := item.(string)
		if !ok || path == "" {
			return nil, fmt.Errorf("file_paths[%d] must be a non-empty string", i)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

type MultiEditTool struct{}
type batchEdit struct{ path, old, new string }
type batchFile struct {
	path, original, updated string
	mode                    os.FileMode
	edits                   int
}

func (*MultiEditTool) Name() string { return "MultiEdit" }
func (*MultiEditTool) Description() string {
	return "Apply exact non-overlapping edits to multiple files in one approved batch"
}
func (*MultiEditTool) Icon() string             { return IconEdit }
func (*MultiEditTool) RequiresPermission() bool { return true }
func (t *MultiEditTool) Schema() core.ToolSchema {
	return core.ToolSchema{Name: t.Name(), Description: "Applies up to 20 exact replacements. Every old_string must match exactly once in the original file. Multiple edits per file are allowed only when their original-text spans do not overlap. All files are validated before any write.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"edits": map[string]any{"type": "array", "maxItems": maxBatchFiles, "items": map[string]any{"type": "object", "properties": map[string]any{"file_path": map[string]any{"type": "string"}, "old_string": map[string]any{"type": "string"}, "new_string": map[string]any{"type": "string"}}, "required": []string{"file_path", "old_string", "new_string"}}}}, "required": []string{"edits"}}}
}
func (t *MultiEditTool) PreparePermission(ctx context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	files, err := t.validate(params, cwd)
	if err != nil {
		return nil, &tool.ToolError{Message: err.Error()}
	}
	var diff strings.Builder
	for _, f := range files {
		d := perm.GenerateDiff(f.path, f.original, f.updated)
		diff.WriteString(d.UnifiedDiff)
		diff.WriteByte('\n')
	}
	meta := &perm.DiffMetadata{UnifiedDiff: diff.String()}
	return &perm.PermissionRequest{ID: tool.GenerateRequestID(), ToolName: t.Name(), FilePath: files[0].path, Description: fmt.Sprintf("Apply %d edit operation(s) across %d file(s)", lenEdits(params), len(files)), DiffMeta: meta}, nil
}
func (t *MultiEditTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	files, err := t.validate(params, cwd)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), err.Error())
	}
	written := make([]int, 0, len(files))
	for i, f := range files {
		if err := writeToolFile(ctx, f.path, []byte(f.updated), f.mode); err != nil {
			var report strings.Builder
			fmt.Fprintf(&report, "Write failed for %s: %v\n", f.path, err)
			for j := len(written) - 1; j >= 0; j-- {
				prior := files[written[j]]
				rollbackErr := writeToolFile(ctx, prior.path, []byte(prior.original), prior.mode)
				if rollbackErr != nil {
					fmt.Fprintf(&report, "%s: rollback failed: %v\n", prior.path, rollbackErr)
				} else {
					recordFileWritten(prior.path)
					fmt.Fprintf(&report, "%s: restored original content\n", prior.path)
				}
			}
			for j, other := range files {
				if j == i {
					fmt.Fprintf(&report, "%s: write failed\n", other.path)
				} else if containsInt(written, j) {
				} else {
					fmt.Fprintf(&report, "%s: not written\n", other.path)
				}
			}
			return toolresult.ToolResult{Success: false, Error: report.String(), Output: report.String(), Metadata: toolresult.ResultMetadata{Title: t.Name(), Icon: t.Icon(), Duration: time.Since(start)}}
		}
		written = append(written, i)
		recordFileWritten(f.path)
	}
	var output strings.Builder
	details := toolresult.MultiFileChangeDetails{Files: make([]toolresult.FileChangeDetails, 0, len(files))}
	hookFiles := make([]any, 0, len(files))
	for _, f := range files {
		d := perm.GenerateDiff(f.path, f.original, f.updated)
		stored, truncated := perm.CapUnifiedDiff(d.UnifiedDiff, maxStoredDiffLines)
		fmt.Fprintf(&output, "Edited %s (%d replacement(s), +%d -%d)\n", f.path, f.edits, d.AddedCount, d.RemovedCount)
		details.Files = append(details.Files, toolresult.FileChangeDetails{Path: f.path, EditCount: f.edits, AddedLines: d.AddedCount, RemovedLines: d.RemovedCount, UnifiedDiff: stored, TruncatedDiffLines: truncated})
		hookFiles = append(hookFiles, map[string]any{"filePath": f.path})
	}
	return toolresult.ToolResult{Success: true, Output: output.String(), Details: details, HookResponse: map[string]any{"files": hookFiles}, Metadata: toolresult.ResultMetadata{Title: t.Name(), Icon: t.Icon(), Duration: time.Since(start)}}
}
func (t *MultiEditTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return t.ExecuteApproved(ctx, params, cwd)
}
func containsInt(items []int, target int) bool {
	for _, i := range items {
		if i == target {
			return true
		}
	}
	return false
}
func lenEdits(params map[string]any) int { v, _ := params["edits"].([]any); return len(v) }
func (t *MultiEditTool) validate(params map[string]any, cwd string) ([]batchFile, error) {
	raw, ok := params["edits"].([]any)
	if !ok {
		return nil, fmt.Errorf("edits must be an array")
	}
	if len(raw) == 0 || len(raw) > maxBatchFiles {
		return nil, fmt.Errorf("edits must contain 1 to %d operations", maxBatchFiles)
	}
	editsByPath := make(map[string][]batchEdit)
	order := []string{}
	for i, v := range raw {
		item, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("edits[%d] must be an object", i)
		}
		p, pok := item["file_path"].(string)
		old, ook := item["old_string"].(string)
		newText, nok := item["new_string"].(string)
		if !pok || p == "" || !ook || old == "" || !nok || old == newText {
			return nil, fmt.Errorf("edits[%d] requires file_path, non-empty old_string, and a different new_string", i)
		}
		p = filepath.Clean(resolveEditPath(p, cwd))
		if _, exists := editsByPath[p]; !exists {
			order = append(order, p)
		}
		editsByPath[p] = append(editsByPath[p], batchEdit{p, normalizeLineEndings(old), normalizeLineEndings(newText)})
	}
	files := make([]batchFile, 0, len(order))
	for _, path := range order {
		originalBytes, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if _, err := requireObservedView(path); err != nil {
			return nil, err
		}
		original := string(originalBytes)
		content := original
		var spans [][2]int
		count := 0
		for _, edit := range editsByPath[path] {
			at := strings.Index(original, edit.old)
			if at < 0 {
				return nil, fmt.Errorf("%s: old_string was not found", path)
			}
			if strings.Index(original[at+len(edit.old):], edit.old) >= 0 {
				return nil, fmt.Errorf("%s: old_string must match exactly once", path)
			}
			end := at + len(edit.old)
			for _, span := range spans {
				if at < span[1] && span[0] < end {
					return nil, fmt.Errorf("%s: edit targets overlap in original content", path)
				}
			}
			spans = append(spans, [2]int{at, end})
			count++
		}
		// Build from the original offsets in descending order, not by searching
		// the changing buffer where replacement text could create a false match.
		fileEdits := editsByPath[path]
		spansWithEdit := make([]struct {
			start, end int
			edit       batchEdit
		}, len(fileEdits))
		for i, edit := range fileEdits {
			start := strings.Index(original, edit.old)
			spansWithEdit[i] = struct {
				start, end int
				edit       batchEdit
			}{start, start + len(edit.old), edit}
		}
		sort.Slice(spansWithEdit, func(i, j int) bool { return spansWithEdit[i].start > spansWithEdit[j].start })
		for _, item := range spansWithEdit {
			content = content[:item.start] + item.edit.new + content[item.end:]
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", path, err)
		}
		if match, detected := secret.CheckContentForSecrets(content); detected {
			return nil, fmt.Errorf("BLOCKED by SecretGuard: detected potential secret (%s: %s) in %s on line %d", match.Rule, match.Masked, path, match.Line)
		}
		files = append(files, batchFile{path: path, original: original, updated: content, mode: info.Mode(), edits: count})
	}
	return files, nil
}

func init() { tool.Register(&MultiReadTool{}); tool.Register(&MultiEditTool{}) }
