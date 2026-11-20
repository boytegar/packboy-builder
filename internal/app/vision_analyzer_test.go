package app

import (
	"context"
	"testing"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
	"github.com/boytegar/packboy-builder/internal/tool/vision"
)

func TestSetVisionAnalyzerConfiguresVisionTool(t *testing.T) {
	registry := tool.NewRegistry()
	visionTool := &visionSetterSpy{}
	registry.Register(visionTool)

	setVisionAnalyzer(registry, llm.Default().Store(), func() string { return "openai/gpt-4.1-mini" }, func() string { return "fallback" })

	if visionTool.analyzer == nil {
		t.Fatal("VisionAnalyze analyzer was not configured")
	}
}

func TestAppVisionAnalyzerUsesConfiguredModel(t *testing.T) {
	analyzer := &appVisionAnalyzer{
		visionModel:  func() string { return "openai/gpt-4.1-mini" },
		currentModel: func() string { return "fallback" },
	}

	if got := analyzer.modelRef(); got != "openai/gpt-4.1-mini" {
		t.Fatalf("modelRef() = %q, want configured vision model", got)
	}
}

func TestAppVisionAnalyzerFallsBackForInherit(t *testing.T) {
	analyzer := &appVisionAnalyzer{
		visionModel:  func() string { return " inherit " },
		currentModel: func() string { return "anthropic/claude-sonnet" },
	}

	if got := analyzer.modelRef(); got != "anthropic/claude-sonnet" {
		t.Fatalf("modelRef() = %q, want current model", got)
	}
}

type visionSetterSpy struct{ analyzer vision.Analyzer }

func (t *visionSetterSpy) Name() string        { return tool.ToolVisionAnalyze }
func (t *visionSetterSpy) Description() string { return "" }
func (t *visionSetterSpy) Icon() string        { return "" }
func (t *visionSetterSpy) Schema() core.ToolSchema {
	return core.ToolSchema{}
}
func (t *visionSetterSpy) Execute(context.Context, map[string]any, string) toolresult.ToolResult {
	return toolresult.ToolResult{}
}
func (t *visionSetterSpy) SetAnalyzer(analyzer vision.Analyzer) { t.analyzer = analyzer }
