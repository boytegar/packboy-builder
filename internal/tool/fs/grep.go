package fs

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconGrep = "🔍"

type GrepTool struct{}

func (t *GrepTool) Name() string        { return "Grep" }
func (t *GrepTool) Description() string { return "Search for regex or literal text across files" }
func (t *GrepTool) Icon() string        { return IconGrep }

func (t *GrepTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "Grep",
		Description: `Search for a regular expression or text pattern across files in a directory or within a specific file.
Returns file paths, line numbers, and matching text lines. Read-only and fast.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern": map[string]any{
					"type":        "string",
					"description": "Regular expression or literal text to search for.",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Root directory or specific file path to search. Defaults to current directory.",
				},
				"case_sensitive": map[string]any{
					"type":        "boolean",
					"description": "Whether search is case-sensitive (default: false).",
				},
				"file_pattern": map[string]any{
					"type":        "string",
					"description": "Optional glob filter for file names (e.g. '*.go', '*.ts').",
				},
				"max_results": map[string]any{
					"type":        "integer",
					"description": "Maximum number of matching lines to return (default: 100, max: 500).",
				},
			},
			"required": []string{"pattern"},
		},
	}
}

var skippedDirs = map[string]bool{
	".git":         true,
	".pcb":         true,
	"node_modules": true,
	"vendor":       true,
	"bin":          true,
	"dist":         true,
	"build":        true,
	".cache":       true,
}

func (t *GrepTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	patternStr := tool.GetString(params, "pattern")
	if patternStr == "" {
		patternStr = tool.GetString(params, "query")
	}
	if patternStr == "" {
		return toolresult.NewErrorResult(t.Name(), "pattern parameter is required")
	}

	searchPath := tool.GetString(params, "path")
	if searchPath == "" {
		searchPath = cwd
	} else if !filepath.IsAbs(searchPath) && cwd != "" {
		searchPath = filepath.Join(cwd, searchPath)
	}

	caseSensitive := tool.GetBool(params, "case_sensitive")
	filePattern := tool.GetString(params, "file_pattern")
	maxResults := tool.GetInt(params, "max_results", 100)
	if maxResults <= 0 || maxResults > 500 {
		maxResults = 100
	}

	regexPattern := patternStr
	if !caseSensitive {
		regexPattern = "(?i)" + regexPattern
	}

	re, err := regexp.Compile(regexPattern)
	if err != nil {
		// Fallback to literal quote if regex compilation failed
		quoted := regexp.QuoteMeta(patternStr)
		if !caseSensitive {
			quoted = "(?i)" + quoted
		}
		var fallbackErr error
		re, fallbackErr = regexp.Compile(quoted)
		if fallbackErr != nil {
			return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("invalid search pattern: %v", err))
		}
	}

	stat, err := os.Stat(searchPath)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("cannot access path %s: %v", searchPath, err))
	}

	var results []string
	matchesCount := 0

	matchFile := func(filePath string) error {
		if filePattern != "" {
			matched, err := filepath.Match(filePattern, filepath.Base(filePath))
			if err != nil || !matched {
				return nil
			}
		}

		f, err := os.Open(filePath)
		if err != nil {
			return nil
		}
		defer f.Close()

		// Read first 512 bytes to check if binary
		header := make([]byte, 512)
		n, err := f.Read(header)
		if err == nil && n > 0 && bytes.IndexByte(header[:n], 0) >= 0 {
			// Binary file, skip
			return nil
		}
		if _, err := f.Seek(0, 0); err != nil {
			return nil
		}

		scanner := bufio.NewScanner(f)
		lineNum := 0
		relPath := filePath
		if cwd != "" {
			if r, err := filepath.Rel(cwd, filePath); err == nil && !strings.HasPrefix(r, "..") {
				relPath = r
			}
		}

		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			lineNum++
			line := scanner.Text()
			if re.MatchString(line) {
				results = append(results, fmt.Sprintf("%s:%d:%s", relPath, lineNum, line))
				matchesCount++
				if matchesCount >= maxResults {
					return filepath.SkipAll
				}
			}
		}
		return nil
	}

	if !stat.IsDir() {
		_ = matchFile(searchPath)
	} else {
		_ = filepath.WalkDir(searchPath, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skippedDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			return matchFile(path)
		})
	}

	if len(results) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("No matches found for pattern %q in %s", patternStr, searchPath),
			Metadata: toolresult.ResultMetadata{
				Title:    t.Name(),
				Icon:     t.Icon(),
				Subtitle: fmt.Sprintf("0 matches (%s)", time.Since(start).Round(time.Millisecond)),
			},
		}
	}

	output := strings.Join(results, "\n")
	if matchesCount >= maxResults {
		output += fmt.Sprintf("\n\n(Results capped at %d matches)", maxResults)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  output,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     t.Icon(),
			Subtitle: fmt.Sprintf("%d match(es)", len(results)),
			Duration: time.Since(start),
		},
	}
}

func init() {
	tool.Register(&GrepTool{})
}
