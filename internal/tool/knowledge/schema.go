package knowledge

import "github.com/boytegar/packboy-builder/internal/core"

// Schema returns the model-facing tool definition for SearchKnowledge.
func (t *SearchKnowledgeTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "SearchKnowledge",
		Description: `Search the skills and knowledge base for relevant techniques, methodologies, or architectural patterns.
Returns matching skills, descriptions, and relevant excerpts.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "Search query (keywords, techniques, concepts, vulnerability types)",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "Max results to return (default: 10)",
				},
			},
			"required": []string{"query"},
		},
	}
}
