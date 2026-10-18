package knowledge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/boytegar/packboy-builder/internal/skill"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconKnowledge = "📚"

// SearchKnowledgeTool searches the skill catalog and knowledge base for relevant techniques and docs.
type SearchKnowledgeTool struct{}

func (t *SearchKnowledgeTool) Name() string        { return "SearchKnowledge" }
func (t *SearchKnowledgeTool) Description() string { return "Search skills and knowledge base" }
func (t *SearchKnowledgeTool) Icon() string        { return IconKnowledge }

type matchResult struct {
	name        string
	scope       string
	description string
	snippet     string
	score       int
}

func (t *SearchKnowledgeTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	query, err := tool.RequireString(params, "query")
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), "query parameter is required")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return toolresult.NewErrorResult(t.Name(), "query cannot be empty")
	}

	limit := tool.GetInt(params, "limit", 10)
	if limit <= 0 {
		limit = 10
	}

	results := searchSkills(query, cwd)
	if len(results) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  fmt.Sprintf("no knowledge found for: %s", query),
			Metadata: toolresult.ResultMetadata{
				Title: t.Name(),
				Icon:  t.Icon(),
			},
		}
	}

	if len(results) > limit {
		results = results[:limit]
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Knowledge results for %q:\n\n", query))
	for _, r := range results {
		sb.WriteString(fmt.Sprintf("### %s (%s)\n", r.name, r.scope))
		if r.description != "" {
			sb.WriteString(fmt.Sprintf("%s\n", r.description))
		}
		if r.snippet != "" {
			sb.WriteString(fmt.Sprintf("> %s\n", r.snippet))
		}
		sb.WriteString("\n")
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  strings.TrimSpace(sb.String()),
		Metadata: toolresult.ResultMetadata{
			Title: t.Name(),
			Icon:  t.Icon(),
		},
	}
}

func searchSkills(query, cwd string) []matchResult {
	q := strings.ToLower(query)
	words := strings.Fields(q)

	var matches []matchResult
	seen := make(map[string]bool)

	// 1. Search skill.DefaultIfInit() if available
	reg := skill.DefaultIfInit()
	if reg != nil {
		for _, s := range reg.List() {
			name := s.FullName()
			if seen[name] {
				continue
			}
			score, snippet := scoreSkill(s, words, q)
			if score > 0 {
				seen[name] = true
				matches = append(matches, matchResult{
					name:        name,
					scope:       s.Scope.String(),
					description: s.Description,
					snippet:     snippet,
					score:       score,
				})
			}
		}
	}

	// 2. Search local directories as fallback / supplement
	dirs := []string{
		filepath.Join(cwd, ".pcb", "skills"),
		filepath.Join(cwd, ".agents", "skills"),
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".pcb", "skills"))
	}

	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			if info.Name() == "SKILL.md" {
				skillDir := filepath.Dir(path)
				rel, _ := filepath.Rel(dir, skillDir)
				name := filepath.ToSlash(rel)
				if seen[name] {
					return nil
				}
				contentBytes, err := os.ReadFile(path)
				if err != nil {
					return nil
				}
				content := string(contentBytes)
				score, snippet := scoreText(name, content, words, q)
				if score > 0 {
					seen[name] = true
					desc := extractDescription(content)
					matches = append(matches, matchResult{
						name:        name,
						scope:       "filesystem",
						description: desc,
						snippet:     snippet,
						score:       score,
					})
				}
			}
			return nil
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].score > matches[j].score
	})

	return matches
}

func scoreSkill(s *skill.Skill, words []string, fullQuery string) (int, string) {
	nameLower := strings.ToLower(s.FullName())
	descLower := strings.ToLower(s.Description)

	score := 0
	if strings.Contains(nameLower, fullQuery) {
		score += 100
	}
	if strings.Contains(descLower, fullQuery) {
		score += 50
	}

	for _, w := range words {
		if strings.Contains(nameLower, w) {
			score += 20
		}
		if strings.Contains(descLower, w) {
			score += 10
		}
	}

	instr := s.GetInstructions()
	instrLower := strings.ToLower(instr)
	snippet := ""
	if strings.Contains(instrLower, fullQuery) {
		score += 15
		snippet = extractSnippet(instr, fullQuery)
	} else {
		for _, w := range words {
			if strings.Contains(instrLower, w) {
				score += 5
				if snippet == "" {
					snippet = extractSnippet(instr, w)
				}
			}
		}
	}

	return score, snippet
}

func scoreText(name, content string, words []string, fullQuery string) (int, string) {
	nameLower := strings.ToLower(name)
	contentLower := strings.ToLower(content)

	score := 0
	if strings.Contains(nameLower, fullQuery) {
		score += 100
	}
	if strings.Contains(contentLower, fullQuery) {
		score += 30
	}

	snippet := ""
	for _, w := range words {
		if strings.Contains(nameLower, w) {
			score += 20
		}
		if strings.Contains(contentLower, w) {
			score += 5
			if snippet == "" {
				snippet = extractSnippet(content, w)
			}
		}
	}
	if snippet == "" && strings.Contains(contentLower, fullQuery) {
		snippet = extractSnippet(content, fullQuery)
	}
	return score, snippet
}

func extractDescription(content string) string {
	lines := strings.Split(content, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "description:") {
			return strings.TrimSpace(strings.TrimPrefix(l, "description:"))
		}
	}
	return ""
}

func extractSnippet(content, matchWord string) string {
	lower := strings.ToLower(content)
	idx := strings.Index(lower, strings.ToLower(matchWord))
	if idx < 0 {
		return ""
	}
	start := idx - 60
	if start < 0 {
		start = 0
	}
	end := idx + len(matchWord) + 60
	if end > len(content) {
		end = len(content)
	}
	snippet := strings.ReplaceAll(content[start:end], "\n", " ")
	return "..." + strings.TrimSpace(snippet) + "..."
}

func init() {
	t := &SearchKnowledgeTool{}
	tool.Register(t)
	tool.RegisterAlias("search_knowledge", t)
}
