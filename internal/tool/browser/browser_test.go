package browser_test

import (
	"context"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool/browser"
)

func TestBrowserTool_Validation(t *testing.T) {
	tl := &browser.BrowserTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	// 1. Unknown action
	res := tl.Execute(ctx, map[string]any{
		"action": "unknown",
	}, cwd)
	if res.Success {
		t.Fatal("expected failure for unknown action")
	}

	// 2. Missing url for navigate
	res2 := tl.Execute(ctx, map[string]any{
		"action": "navigate",
	}, cwd)
	if res2.Success {
		t.Fatal("expected failure for navigate without url")
	}

	// 3. Missing selector for click
	res3 := tl.Execute(ctx, map[string]any{
		"action": "click",
	}, cwd)
	if res3.Success {
		t.Fatal("expected failure for click without selector")
	}

	// 4. Missing path for screenshot
	res4 := tl.Execute(ctx, map[string]any{
		"action": "screenshot",
	}, cwd)
	if res4.Success {
		t.Fatal("expected failure for screenshot without path")
	}

	// 5. Missing code for eval
	res5 := tl.Execute(ctx, map[string]any{
		"action": "eval",
	}, cwd)
	if res5.Success {
		t.Fatal("expected failure for eval without code")
	}

	// 6. Missing text for type
	res6 := tl.Execute(ctx, map[string]any{
		"action":   "type",
		"selector": "input",
	}, cwd)
	if res6.Success {
		t.Fatal("expected failure for type without text")
	}
}

func TestBrowserTool_ConsoleEmpty(t *testing.T) {
	tl := &browser.BrowserTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	res := tl.Execute(ctx, map[string]any{
		"action": "console",
	}, cwd)
	if !res.Success {
		t.Fatalf("reading console on fresh session should succeed, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "No console logs recorded") {
		t.Errorf("expected no console logs message, got: %s", res.Output)
	}
}

func TestBrowserTool_UnavailableWithoutChrome(t *testing.T) {
	tl := &browser.BrowserTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	// In environment without chrome, navigate should return clear error
	res := tl.Execute(ctx, map[string]any{
		"action":  "navigate",
		"url":     "http://127.0.0.1:9999",
		"timeout": 1,
	}, cwd)
	if res.Success {
		t.Fatal("expected failure when browser cannot start or connect")
	}
	if !strings.Contains(res.Error, "Chrome/Chromium") && !strings.Contains(res.Error, "failed") {
		t.Errorf("expected informative error message, got: %s", res.Error)
	}

	// Always cleanup
	tl.Execute(ctx, map[string]any{"action": "close"}, cwd)
}

func TestBrowserTool_CloseWhenNotStarted(t *testing.T) {
	tl := &browser.BrowserTool{}
	ctx := context.Background()
	cwd := t.TempDir()

	res := tl.Execute(ctx, map[string]any{
		"action": "close",
	}, cwd)
	if !res.Success {
		t.Fatalf("closing inactive browser should succeed, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "closed") && !strings.Contains(res.Output, "not running") {
		t.Errorf("expected close message, got: %s", res.Output)
	}
}
