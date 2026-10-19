package astedit

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/indexer"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconASTEdit = "🌲"

func init() {
	tool.Register(&ASTEditTool{})
}

type ASTEditTool struct{}

func (t *ASTEditTool) Name() string { return tool.ToolASTEdit }

func (t *ASTEditTool) Description() string {
	return "Structural AST-aware code rewrite. Uses native Go AST parser for Go files, and ast-grep for multi-language projects."
}

func (t *ASTEditTool) Icon() string { return IconASTEdit }

func (t *ASTEditTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"files": map[string]any{
					"type":        "string",
					"description": "Target file path or glob pattern to rewrite.",
				},
				"pattern": map[string]any{
					"type":        "string",
					"description": "AST structural pattern with $metavariables (e.g. 'fmt.Println($MSG)' or 'func Add($A, $B int) int').",
				},
				"rewrite": map[string]any{
					"type":        "string",
					"description": "Replacement code template using bound $metavariables.",
				},
				"lang": map[string]any{
					"type":        "string",
					"description": "Optional language override ('go', 'typescript', 'python', 'rust'). Auto-detected from file extension if omitted.",
				},
			},
			"required": []string{"files", "pattern", "rewrite"},
		},
	}
}

var safePathRe = regexp.MustCompile(`^[a-zA-Z0-9_./*-]+$`)

func (t *ASTEditTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	files := tool.GetString(params, "files")
	pattern := tool.GetString(params, "pattern")
	rewrite := tool.GetString(params, "rewrite")
	lang := tool.GetString(params, "lang")

	if files == "" || pattern == "" {
		return toolresult.NewErrorResult(t.Name(), "files and pattern are required")
	}

	targetPath := files
	if !filepath.IsAbs(targetPath) {
		targetPath = filepath.Join(cwd, targetPath)
	}

	if lang == "" {
		lang = detectLang(targetPath)
	}

	// Native Go AST handler
	if lang == "go" || strings.HasSuffix(targetPath, ".go") {
		out, err := RewriteGoFile(targetPath, pattern, rewrite)
		if err != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("Go AST rewrite failed: %v", err))
		}
		indexer.SyncFile(targetPath)
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("Successfully applied AST rewrite to %s.\n%s", targetPath, out),
			Metadata: toolresult.ResultMetadata{
				Title:    t.Name(),
				Icon:     IconASTEdit,
				Subtitle: fmt.Sprintf("Rewrote %s", filepath.Base(targetPath)),
			},
		}
	}

	// External ast-grep fallback for other languages
	bin := findAstGrepBin()
	if bin == "" {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf(
			"ast-grep binary is not installed on this system. Native Go AST is built-in for .go files, but for %s files ast-grep is required.\nRun: cargo install ast-grep or npm install -g @ast-grep/cli",
			lang,
		))
	}

	cmdArgs := []string{"run", "--pattern", pattern, "--rewrite", rewrite, "--update-all", targetPath}
	if lang != "" {
		cmdArgs = append(cmdArgs, "--lang", lang)
	}

	cmd := exec.CommandContext(ctx, bin, cmdArgs...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("ast-grep error: %v\n%s", err, stderr.String()))
	}
	if out == "" {
		out = "(no changes — pattern did not match)"
	} else {
		indexer.SyncFile(targetPath)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  out,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     IconASTEdit,
			Subtitle: "ast-grep rewrite",
		},
	}
}

func detectLang(path string) string {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	switch ext {
	case "go":
		return "go"
	case "py", "pyi":
		return "python"
	case "ts":
		return "typescript"
	case "tsx":
		return "tsx"
	case "js":
		return "javascript"
	case "jsx":
		return "javascript"
	case "rs":
		return "rust"
	default:
		return ""
	}
}

func findAstGrepBin() string {
	for _, b := range []string{"ast-grep", "sg"} {
		if p, err := exec.LookPath(b); err == nil {
			if b == "sg" && strings.Contains(p, "/usr/bin/sg") {
				continue
			}
			return b
		}
	}
	return ""
}
