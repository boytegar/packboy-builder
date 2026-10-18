package vision

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/image"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconVision = "👁️"

// Analyzer describes a callable vision engine for analyzing images.
type Analyzer interface {
	Analyze(ctx context.Context, img core.Image, question string) (string, error)
}

// VisionAnalyzeTool reads and analyzes an image file using a vision model.
type VisionAnalyzeTool struct {
	mu       sync.RWMutex
	analyzer Analyzer
}

// NewVisionAnalyzeTool returns a new VisionAnalyzeTool instance.
func NewVisionAnalyzeTool() *VisionAnalyzeTool {
	return &VisionAnalyzeTool{}
}

func (t *VisionAnalyzeTool) Name() string        { return "VisionAnalyze" }
func (t *VisionAnalyzeTool) Description() string { return "Read and analyze an image file" }
func (t *VisionAnalyzeTool) Icon() string        { return IconVision }

// SetAnalyzer configures the runtime vision engine.
func (t *VisionAnalyzeTool) SetAnalyzer(a Analyzer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.analyzer = a
}

func (t *VisionAnalyzeTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	path, err := tool.RequireString(params, "path")
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), "path parameter is required")
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return toolresult.NewErrorResult(t.Name(), "path cannot be empty")
	}

	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}

	img, err := image.Load(path)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("cannot read image %s: %v", path, err))
	}

	question := tool.GetString(params, "question")
	if question == "" {
		question = "Describe this image in detail. What do you see?"
	}

	t.mu.RLock()
	analyzer := t.analyzer
	t.mu.RUnlock()

	if analyzer == nil {
		return toolresult.ToolResult{
			Success: true,
			Output: fmt.Sprintf("IMAGE_READY\nformat: %s\nsize: %d bytes\nfilename: %s\npath: %s\nquestion: %s",
				img.MediaType, img.Size, img.FileName, path, question),
			Metadata: toolresult.ResultMetadata{
				Title: t.Name(),
				Icon:  t.Icon(),
			},
		}
	}

	answer, err := analyzer.Analyze(ctx, img, question)
	if err != nil {
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("vision error: %v", err))
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  answer,
		Metadata: toolresult.ResultMetadata{
			Title: t.Name(),
			Icon:  t.Icon(),
		},
	}
}

func init() {
	t := NewVisionAnalyzeTool()
	tool.Register(t)
	tool.RegisterAlias("vision_analyze", t)
}
