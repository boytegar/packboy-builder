package security

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/secret"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconSecretScan = "🔒"

func init() {
	tool.Register(&SecretScanTool{})
}

type SecretScanTool struct{}

func (t *SecretScanTool) Name() string { return tool.ToolSecretScan }

func (t *SecretScanTool) Description() string {
	return "Scan files, directories, or content for exposed secrets, tokens, API keys, or private keys."
}

func (t *SecretScanTool) Icon() string { return IconSecretScan }

func (t *SecretScanTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File or directory path to scan. Defaults to the current working directory if omitted.",
				},
				"content": map[string]any{
					"type":        "string",
					"description": "Optional raw string content to scan directly instead of reading from disk.",
				},
			},
		},
	}
}

func (t *SecretScanTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	content, hasContent := params["content"].(string)
	if hasContent && strings.TrimSpace(content) != "" {
		matches := secret.DetectSecrets(content)
		return formatScanResult(t.Name(), matches, "memory buffer")
	}

	targetPath := tool.GetString(params, "path")
	if targetPath == "" {
		targetPath = cwd
	} else if !filepath.IsAbs(targetPath) {
		targetPath = filepath.Join(cwd, targetPath)
	}

	matches, err := secret.ScanPath(targetPath)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("failed to scan path %s: %v", targetPath, err))
	}

	return formatScanResult(t.Name(), matches, targetPath)
}

func formatScanResult(toolName string, matches []secret.Match, target string) toolresult.ToolResult {
	if len(matches) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("No secrets detected in %s.", target),
			Metadata: toolresult.ResultMetadata{
				Title:    toolName,
				Icon:     IconSecretScan,
				Subtitle: "Clean (0 secrets)",
			},
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "⚠️ Detected %d potential secret(s) in %s:\n\n", len(matches), target)
	for i, m := range matches {
		loc := ""
		if m.FilePath != "" {
			loc = fmt.Sprintf("%s:%d", m.FilePath, m.Line)
		} else {
			loc = fmt.Sprintf("line %d", m.Line)
		}
		fmt.Fprintf(&sb, "%d. [%s] %s\n   Preview: %s\n   Location: %s\n", i+1, m.Rule, m.Description, m.Masked, loc)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  sb.String(),
		Metadata: toolresult.ResultMetadata{
			Title:     toolName,
			Icon:      IconSecretScan,
			Subtitle:  fmt.Sprintf("⚠️ %d secret(s) found", len(matches)),
			LineCount: len(matches),
		},
	}
}
