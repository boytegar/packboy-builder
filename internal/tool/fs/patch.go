package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/lsp"
	"github.com/boytegar/packboy-builder/internal/secret"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconPatch = "🩹"

// PatchTool performs a targeted exact-string patch with single-match guarantee and unified diff output.
type PatchTool struct{}

func (t *PatchTool) Name() string { return "Patch" }
func (t *PatchTool) Description() string {
	return "Edit a file with a targeted exact replacement (Hiroto-style patch)"
}
func (t *PatchTool) Icon() string { return IconPatch }

func (t *PatchTool) RequiresPermission() bool { return true }

func (t *PatchTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "Patch",
		Description: `Edit a file by replacing old_string with new_string.
Finds the exact match and ensures it occurs exactly once before replacing.
Outputs a unified diff and runs LSP diagnostics on the edited file.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File path to edit (relative or absolute)",
				},
				"file_path": map[string]any{
					"type":        "string",
					"description": "Alias for path",
				},
				"old_string": map[string]any{
					"type":        "string",
					"description": "Exact text to find and replace (must match exactly once in the file)",
				},
				"new_string": map[string]any{
					"type":        "string",
					"description": "Replacement text (use empty string to delete)",
				},
			},
			"required": []string{"old_string", "new_string"},
		},
	}
}

func parsePatchArgs(params map[string]any, cwd string) (path, oldStr, newStr string, err error) {
	path = tool.GetString(params, "path")
	if path == "" {
		path = tool.GetString(params, "file_path")
	}
	if path == "" {
		return "", "", "", fmt.Errorf("path or file_path is required")
	}

	oldStr, err = tool.RequireString(params, "old_string")
	if err != nil {
		return "", "", "", fmt.Errorf("old_string is required")
	}

	newStr = tool.GetString(params, "new_string")
	if oldStr == newStr {
		return "", "", "", fmt.Errorf("new_string must differ from old_string")
	}

	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}

	return path, oldStr, newStr, nil
}

func (t *PatchTool) PreparePermission(ctx context.Context, params map[string]any, cwd string) (*perm.PermissionRequest, error) {
	filePath, oldStr, newStr, err := parsePatchArgs(params, cwd)
	if err != nil {
		return nil, &tool.ToolError{Message: err.Error()}
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return nil, &tool.ToolError{Message: fmt.Sprintf("cannot read %s: %v", filePath, err)}
	}
	content := string(contentBytes)

	count := strings.Count(content, oldStr)
	if count == 0 {
		return nil, &tool.ToolError{Message: fmt.Sprintf("old_string not found in %s", filePath)}
	}
	if count > 1 {
		return nil, &tool.ToolError{Message: fmt.Sprintf("old_string appears %d times in %s — use a more specific match with surrounding context", count, filePath)}
	}

	newContent := strings.Replace(content, oldStr, newStr, 1)
	if match, detected := secret.CheckContentForSecrets(newContent); detected {
		return nil, &tool.ToolError{Message: fmt.Sprintf("BLOCKED by SecretGuard: detected potential secret (%s: %s) on line %d.", match.Rule, match.Masked, match.Line)}
	}

	return &perm.PermissionRequest{
		ID:          tool.GenerateRequestID(),
		ToolName:    t.Name(),
		FilePath:    filePath,
		Description: "Patch file text",
		DiffMeta:    perm.GenerateDiff(filePath, content, newContent),
	}, nil
}

func (t *PatchTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	return t.ExecuteApproved(ctx, params, cwd)
}

func (t *PatchTool) ExecuteApproved(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	filePath, oldStr, newStr, err := parsePatchArgs(params, cwd)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), err.Error())
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("cannot read %s: %v", filePath, err))
	}
	content := string(contentBytes)

	count := strings.Count(content, oldStr)
	if count == 0 {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("old_string not found in %s", filePath))
	}
	if count > 1 {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("old_string appears %d times in %s — use a more specific match with surrounding context", count, filePath))
	}

	newContent := strings.Replace(content, oldStr, newStr, 1)
	if match, detected := secret.CheckContentForSecrets(newContent); detected {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("BLOCKED by SecretGuard: detected potential secret (%s: %s) on line %d. Refusing to patch.", match.Rule, match.Masked, match.Line))
	}

	mode := os.FileMode(0o644)
	if info, err := os.Stat(filePath); err == nil {
		mode = info.Mode()
	}
	if err := os.WriteFile(filePath, []byte(newContent), mode); err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("failed to write %s: %v", filePath, err))
	}
	recordFileWritten(filePath)

	diff := perm.GenerateDiff(filePath, content, newContent)
	storedDiff, truncatedDiffLines := perm.CapUnifiedDiff(diff.UnifiedDiff, maxStoredDiffLines)

	lines := strings.Count(newContent, "\n") + 1
	output := fmt.Sprintf("Patched %s (%d lines, 1 replacement, +%d -%d)\n%s", filePath, lines, diff.AddedCount, diff.RemovedCount, storedDiff)

	res := toolresult.ToolResult{
		Success: true,
		Output:  output,
		Details: toolresult.FileChangeDetails{
			Path:               filePath,
			EditCount:          1,
			AddedLines:         diff.AddedCount,
			RemovedLines:       diff.RemovedCount,
			UnifiedDiff:        storedDiff,
			TruncatedDiffLines: truncatedDiffLines,
		},
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     t.Icon(),
			Subtitle: filePath,
			Duration: time.Since(start),
		},
	}
	lsp.AppendDiagnostics(&res, filePath)
	return res
}

func init() {
	t := &PatchTool{}
	tool.Register(t)
	tool.RegisterAlias("patch", t)
}
