package fs

import (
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

const IconGlob = "📁"

type GlobTool struct{}

func (t *GlobTool) Name() string        { return "Glob" }
func (t *GlobTool) Description() string { return "Find files matching a glob pattern" }
func (t *GlobTool) Icon() string        { return IconGlob }

func (t *GlobTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "Glob",
		Description: `Find files matching a glob pattern (e.g. '**/*.go', 'src/**/*.tsx', '*.json').
Returns list of matching file paths relative to the search directory. Read-only and fast.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern": map[string]any{
					"type":        "string",
					"description": "Glob pattern (supports wildcards * and recursive **).",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Root directory to search from. Defaults to current directory.",
				},
				"max_results": map[string]any{
					"type":        "integer",
					"description": "Maximum number of paths to return (default: 200, max: 1000).",
				},
			},
			"required": []string{"pattern"},
		},
	}
}

// globToRegex converts a glob pattern (including **) to an equivalent regular expression.
func globToRegex(pattern string) (*regexp.Regexp, error) {
	// Normalize path separators
	pattern = filepath.ToSlash(pattern)
	var sb strings.Builder
	sb.WriteString("^")

	i := 0
	n := len(pattern)
	for i < n {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < n && pattern[i+1] == '*' {
				// ** pattern
				i += 2
				if i < n && pattern[i] == '/' {
					i++
					sb.WriteString("(?:.+/)?")
				} else {
					sb.WriteString(".*")
				}
				continue
			}
			// single * pattern
			sb.WriteString("[^/]*")
		case '?':
			sb.WriteString("[^/]")
		case '.', '+', '(', ')', '[', ']', '{', '}', '^', '$', '|', '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		default:
			sb.WriteByte(c)
		}
		i++
	}

	sb.WriteString("$")
	return regexp.Compile(sb.String())
}

func (t *GlobTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	start := time.Now()
	patternStr := tool.GetString(params, "pattern")
	if patternStr == "" {
		return toolresult.NewErrorResult(t.Name(), "pattern parameter is required")
	}

	searchPath := tool.GetString(params, "path")
	if searchPath == "" {
		searchPath = cwd
	} else if !filepath.IsAbs(searchPath) && cwd != "" {
		searchPath = filepath.Join(cwd, searchPath)
	}

	maxResults := tool.GetInt(params, "max_results", 200)
	if maxResults <= 0 || maxResults > 1000 {
		maxResults = 200
	}

	re, err := globToRegex(patternStr)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("invalid glob pattern %q: %v", patternStr, err))
	}

	stat, err := os.Stat(searchPath)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("cannot access path %s: %v", searchPath, err))
	}

	var matchedPaths []string
	if !stat.IsDir() {
		rel := filepath.Base(searchPath)
		if re.MatchString(rel) {
			matchedPaths = append(matchedPaths, rel)
		}
	} else {
		_ = filepath.WalkDir(searchPath, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != searchPath && skippedDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}

			rel, err := filepath.Rel(searchPath, path)
			if err != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)

			if re.MatchString(relSlash) {
				matchedPaths = append(matchedPaths, relSlash)
				if len(matchedPaths) >= maxResults {
					return filepath.SkipAll
				}
			}
			return nil
		})
	}

	if len(matchedPaths) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("No files found matching pattern %q in %s", patternStr, searchPath),
			Metadata: toolresult.ResultMetadata{
				Title:    t.Name(),
				Icon:     t.Icon(),
				Subtitle: "0 matches",
			},
		}
	}

	output := strings.Join(matchedPaths, "\n")
	if len(matchedPaths) >= maxResults {
		output += fmt.Sprintf("\n\n(Results capped at %d paths)", maxResults)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  output,
		Metadata: toolresult.ResultMetadata{
			Title:    t.Name(),
			Icon:     t.Icon(),
			Subtitle: fmt.Sprintf("%d file(s)", len(matchedPaths)),
			Duration: time.Since(start),
		},
	}
}

func init() {
	tool.Register(&GlobTool{})
}
