package vision

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
)

type mockAnalyzer struct {
	calledWithQuestion string
}

func (m *mockAnalyzer) Analyze(ctx context.Context, img core.Image, question string) (string, error) {
	m.calledWithQuestion = question
	return "Mock vision analysis: " + question, nil
}

func TestVisionAnalyzeRegistered(t *testing.T) {
	tl, ok := tool.Get("VisionAnalyze")
	if !ok {
		t.Fatal("VisionAnalyze not registered")
	}
	if tl.Name() != "VisionAnalyze" {
		t.Errorf("expected VisionAnalyze, got %s", tl.Name())
	}
	alias, ok := tool.Get("vision_analyze")
	if !ok {
		t.Fatal("vision_analyze alias not registered")
	}
	if alias.Name() != "VisionAnalyze" {
		t.Errorf("expected alias to resolve to VisionAnalyze, got %s", alias.Name())
	}
}

func TestVisionAnalyzeFallback(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "test.png")
	// Small 1x1 valid PNG
	pngData := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(imgPath, pngData, 0o644); err != nil {
		t.Fatal(err)
	}

	tl, _ := tool.Get("VisionAnalyze")
	vt := tl.(*VisionAnalyzeTool)
	vt.SetAnalyzer(nil) // test fallback

	res := vt.Execute(context.Background(), map[string]any{"path": "test.png"}, tmpDir)
	if !res.Success {
		t.Fatalf("expected success, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "IMAGE_READY") {
		t.Errorf("expected IMAGE_READY in output, got: %s", res.Output)
	}

	// Test with mock analyzer
	mock := &mockAnalyzer{}
	vt.SetAnalyzer(mock)
	res2 := vt.Execute(context.Background(), map[string]any{"path": "test.png", "question": "Is it a cat?"}, tmpDir)
	if !res2.Success {
		t.Fatalf("expected success with analyzer, got error: %s", res2.Error)
	}
	if !strings.Contains(res2.Output, "Is it a cat?") {
		t.Errorf("expected question in output, got: %s", res2.Output)
	}
}
