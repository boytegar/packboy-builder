package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

const IconBrowser = "🌐"

var (
	browserMu      sync.Mutex
	browserCtx     context.Context
	browserCancel  context.CancelFunc
	allocCancel    context.CancelFunc
	consoleLogs    []string
	lastVisitedURL string
)

func init() {
	tool.Register(&BrowserTool{})
}

type BrowserTool struct{}

func (t *BrowserTool) Name() string { return tool.ToolBrowser }

func (t *BrowserTool) Description() string {
	return "Headless browser for frontend UI verification, screenshots, and console error inspection. Actions: navigate, screenshot, console, click, type, eval, close."
}

func (t *BrowserTool) Icon() string { return IconBrowser }

func (t *BrowserTool) Schema() core.ToolSchema {
	return core.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"navigate", "screenshot", "console", "click", "type", "eval", "close"},
					"description": "Browser action: navigate (load URL), screenshot (capture page to file), console (dump recent console logs/errors), click (click element by CSS selector), type (type into element), eval (run JS expression), close (terminate session).",
				},
				"url": map[string]any{
					"type":        "string",
					"description": "Target URL (e.g. 'http://localhost:3000' or 'https://example.com'). Required for navigate and optional for screenshot.",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Output image file path (.png) required for screenshot.",
				},
				"selector": map[string]any{
					"type":        "string",
					"description": "CSS selector of element for click or type.",
				},
				"text": map[string]any{
					"type":        "string",
					"description": "Text to type into input element for action 'type'.",
				},
				"code": map[string]any{
					"type":        "string",
					"description": "JavaScript code to evaluate in page context for action 'eval'.",
				},
				"timeout": map[string]any{
					"type":        "integer",
					"description": "Action timeout in seconds (default: 30).",
				},
			},
			"required": []string{"action"},
		},
	}
}

func (t *BrowserTool) Execute(ctx context.Context, params map[string]any, cwd string) toolresult.ToolResult {
	action := strings.ToLower(tool.GetString(params, "action"))
	timeoutSec := tool.GetInt(params, "timeout", 30)
	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	switch action {
	case "close":
		return closeBrowserSession()

	case "console":
		return dumpConsoleLogs()

	case "navigate":
		url := tool.GetString(params, "url")
		if url == "" {
			return toolresult.NewErrorResult(t.Name(), "url is required for action: navigate")
		}
		return navigateToURL(ctx, url, timeoutSec)

	case "screenshot":
		path := tool.GetString(params, "path")
		if path == "" {
			return toolresult.NewErrorResult(t.Name(), "path is required for action: screenshot")
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		url := tool.GetString(params, "url")
		return captureScreenshot(ctx, url, path, timeoutSec)

	case "click":
		selector := tool.GetString(params, "selector")
		if selector == "" {
			return toolresult.NewErrorResult(t.Name(), "selector is required for action: click")
		}
		return clickElement(ctx, selector, timeoutSec)

	case "type":
		selector := tool.GetString(params, "selector")
		text := tool.GetString(params, "text")
		if selector == "" {
			return toolresult.NewErrorResult(t.Name(), "selector is required for action: type")
		}
		return typeText(ctx, selector, text, timeoutSec)

	case "eval":
		code := tool.GetString(params, "code")
		if code == "" {
			return toolresult.NewErrorResult(t.Name(), "code is required for action: eval")
		}
		return evalInPage(ctx, code, timeoutSec)

	default:
		return toolresult.NewErrorResult(t.Name(), fmt.Sprintf("unknown action %q (supported: navigate, screenshot, console, click, type, eval, close)", action))
	}
}

func ensureBrowser(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc, error) {
	browserMu.Lock()
	defer browserMu.Unlock()

	if browserCtx != nil && browserCtx.Err() == nil {
		actionCtx, cancel := context.WithTimeout(browserCtx, timeout)
		return actionCtx, cancel, nil
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Headless,
		chromedp.DisableGPU,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("ignore-certificate-errors", true),
	)

	allocCtx, aCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	allocCancel = aCancel

	bCtx, bCancel := chromedp.NewContext(allocCtx)
	browserCtx = bCtx
	browserCancel = bCancel
	consoleLogs = nil

	// Capture console log events
	messages := chromedp.Console(bCtx)
	go func() {
		for msg, err := range messages {
			if err != nil {
				return
			}
			browserMu.Lock()
			consoleLogs = append(consoleLogs, fmt.Sprintf("[%s] %s", msg.Type, msg.Text))
			if len(consoleLogs) > 200 {
				consoleLogs = consoleLogs[len(consoleLogs)-200:]
			}
			browserMu.Unlock()
		}
	}()

	actionCtx, cancel := context.WithTimeout(bCtx, timeout)
	return actionCtx, cancel, nil
}

func closeBrowserSession() toolresult.ToolResult {
	browserMu.Lock()
	defer browserMu.Unlock()

	if browserCancel == nil {
		return toolresult.ToolResult{
			Success: true,
			Output:  "Browser session is not running.",
			Metadata: toolresult.ResultMetadata{
				Title:    tool.ToolBrowser,
				Icon:     IconBrowser,
				Subtitle: "Not running",
			},
		}
	}

	browserCancel()
	if allocCancel != nil {
		allocCancel()
	}
	browserCtx = nil
	browserCancel = nil
	allocCancel = nil
	consoleLogs = nil
	lastVisitedURL = ""

	return toolresult.ToolResult{
		Success: true,
		Output:  "Browser session closed.",
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: "Closed",
		},
	}
}

func dumpConsoleLogs() toolresult.ToolResult {
	browserMu.Lock()
	defer browserMu.Unlock()

	if len(consoleLogs) == 0 {
		return toolresult.ToolResult{
			Success: true,
			Output:  "No console logs recorded in current session.",
			Metadata: toolresult.ResultMetadata{
				Title:    tool.ToolBrowser,
				Icon:     IconBrowser,
				Subtitle: "0 console logs",
			},
		}
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  strings.Join(consoleLogs, "\n"),
		Metadata: toolresult.ResultMetadata{
			Title:     tool.ToolBrowser,
			Icon:      IconBrowser,
			Subtitle:  fmt.Sprintf("%d console log entries", len(consoleLogs)),
			LineCount: len(consoleLogs),
		},
	}
}

func navigateToURL(ctx context.Context, url string, timeoutSec int) toolresult.ToolResult {
	timeout := time.Duration(timeoutSec) * time.Second
	actCtx, cancel, err := ensureBrowser(ctx, timeout)
	if err != nil {
		return browserUnavailableError(err)
	}
	defer cancel()

	if err := chromedp.Do(actCtx, chromedp.Navigate(url)); err != nil {
		return handleBrowserError("navigation to "+url, err)
	}

	title, _ := chromedp.Run(actCtx, chromedp.Title())
	bodyText, _ := chromedp.Run(actCtx, chromedp.Text("body", chromedp.AtLeast(0)))

	browserMu.Lock()
	lastVisitedURL = url
	browserMu.Unlock()

	if len(bodyText) > 2000 {
		bodyText = bodyText[:2000] + "... [truncated]"
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Navigated to: %s\nTitle: %s\n\nPage text excerpt:\n%s", url, title, bodyText),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: title,
		},
	}
}

func captureScreenshot(ctx context.Context, url, outputPath string, timeoutSec int) toolresult.ToolResult {
	timeout := time.Duration(timeoutSec) * time.Second
	actCtx, cancel, err := ensureBrowser(ctx, timeout)
	if err != nil {
		return browserUnavailableError(err)
	}
	defer cancel()

	if url != "" {
		if err := chromedp.Do(actCtx, chromedp.Navigate(url)); err != nil {
			return handleBrowserError("navigation to "+url, err)
		}
	}

	buf, err := chromedp.Run(actCtx, chromedp.FullScreenshot(90))
	if err != nil {
		return handleBrowserError("screenshot", err)
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return toolresult.NewErrorResult(tool.ToolBrowser, err.Error())
	}

	if err := os.WriteFile(outputPath, buf, 0644); err != nil {
		return toolresult.NewErrorResult(tool.ToolBrowser, fmt.Sprintf("failed to save screenshot: %v", err))
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Screenshot captured and saved to %s (%d bytes).", outputPath, len(buf)),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: filepath.Base(outputPath),
		},
	}
}

func clickElement(ctx context.Context, selector string, timeoutSec int) toolresult.ToolResult {
	timeout := time.Duration(timeoutSec) * time.Second
	actCtx, cancel, err := ensureBrowser(ctx, timeout)
	if err != nil {
		return browserUnavailableError(err)
	}
	defer cancel()

	err = chromedp.Do(actCtx, chromedp.Click(selector))
	if err != nil {
		return handleBrowserError(fmt.Sprintf("click on %s", selector), err)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Successfully clicked element %s.", selector),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: fmt.Sprintf("Clicked %s", selector),
		},
	}
}

func typeText(ctx context.Context, selector, text string, timeoutSec int) toolresult.ToolResult {
	timeout := time.Duration(timeoutSec) * time.Second
	actCtx, cancel, err := ensureBrowser(ctx, timeout)
	if err != nil {
		return browserUnavailableError(err)
	}
	defer cancel()

	err = chromedp.Do(actCtx, chromedp.SendKeys(selector, text))
	if err != nil {
		return handleBrowserError(fmt.Sprintf("type into %s", selector), err)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Successfully typed into element %s.", selector),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: fmt.Sprintf("Typed into %s", selector),
		},
	}
}

func evalInPage(ctx context.Context, code string, timeoutSec int) toolresult.ToolResult {
	timeout := time.Duration(timeoutSec) * time.Second
	actCtx, cancel, err := ensureBrowser(ctx, timeout)
	if err != nil {
		return browserUnavailableError(err)
	}
	defer cancel()

	result, err := chromedp.Run(actCtx, chromedp.Evaluate[any](code))
	if err != nil {
		return handleBrowserError("eval", err)
	}

	return toolresult.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("%v", result),
		Metadata: toolresult.ResultMetadata{
			Title:    tool.ToolBrowser,
			Icon:     IconBrowser,
			Subtitle: "Eval result",
		},
	}
}

func isBrowserUnavailable(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "executable file not found") ||
		strings.Contains(s, "no such file or directory") ||
		strings.Contains(s, "failed to start") ||
		strings.Contains(s, "exec:")
}

func handleBrowserError(op string, err error) toolresult.ToolResult {
	if isBrowserUnavailable(err) {
		return browserUnavailableError(err)
	}
	return toolresult.NewErrorResult(tool.ToolBrowser, fmt.Sprintf("%s failed: %v", op, err))
}

func browserUnavailableError(err error) toolresult.ToolResult {
	return toolresult.NewErrorResult(tool.ToolBrowser, fmt.Sprintf(
		"Chrome/Chromium headless browser could not be started: %v\nTo use the Browser tool, ensure Chromium or Google Chrome is installed on the host system (e.g., apt install chromium / pacman -S chromium).",
		err,
	))
}
