package vision

import "github.com/boytegar/packboy-builder/internal/core"

// Schema returns the model-facing tool definition for VisionAnalyze.
func (t *VisionAnalyzeTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name: "VisionAnalyze",
		Description: `Read and analyze an image file (PNG, JPEG, GIF, WebP).
Sends the image to a vision-capable model with an optional question or inspection request.`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Path to the image file (relative or absolute)",
				},
				"question": map[string]any{
					"type":        "string",
					"description": "Optional: what to look for or describe in the image (defaults to a general description)",
				},
			},
			"required": []string{"path"},
		},
	}
}
