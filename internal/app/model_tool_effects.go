// Side effects triggered by tool calls: cwd-changing tools (Bash, worktree),
// file-touching tools (Write/Edit/Read), and large-output persistence
// (oversized ToolResult.Content gets paged out to a blob and replaced with a
// preview + reference). Background tasks are not tracked from here — they are
// tracked from the task manager's lifecycle notifications (wireTaskLifecycle),
// which fire early enough that a task cannot finish before its entry exists.
package app

import (
	"fmt"
	"unicode/utf8"

	"github.com/boytegar/packboy-builder/internal/app/kit"
	"github.com/boytegar/packboy-builder/internal/core"
)

func (m *model) applyToolSideEffects(toolName string, sideEffect any) {
	resp, ok := sideEffect.(map[string]any)
	if !ok {
		return
	}
	switch toolName {
	case "Bash":
		if newCwd := kit.MapString(resp, "cwd"); newCwd != "" {
			m.changeCwd(newCwd)
		}
	case "Write", "Edit", "MultiEdit", "MultiWrite":
		if files, ok := resp["files"].([]any); ok {
			for _, file := range files {
				fileData, ok := file.(map[string]any)
				if !ok {
					continue
				}
				m.applyFileWriteSideEffects(kit.MapString(fileData, "filePath"), toolName)
			}
		}
		m.applyFileWriteSideEffects(kit.MapString(resp, "filePath"), toolName)
	case "Read", "MultiRead":
		if fileData, ok := resp["file"].(map[string]any); ok {
			m.touchReadFile(kit.MapString(fileData, "filePath"))
		}
		if files, ok := resp["files"].([]any); ok {
			for _, file := range files {
				fileData, ok := file.(map[string]any)
				if !ok {
					continue
				}
				m.touchReadFile(kit.MapString(fileData, "filePath"))
			}
		}
	}
}

func (m *model) applyFileWriteSideEffects(filePath, toolName string) {
	if filePath == "" {
		return
	}
	m.fireFileChanged(filePath, toolName)
	m.reloadPersonasIfChanged(filePath)
	m.reloadAgentsIfChanged(filePath)
	if m.env.FileCache != nil {
		m.env.FileCache.Touch(filePath)
	}
}

func (m *model) touchReadFile(filePath string) {
	if filePath != "" && m.env.FileCache != nil {
		m.env.FileCache.Touch(filePath)
	}
}

func (m *model) persistOverflow(result *core.ToolResult) {
	const overflowThreshold = 100_000
	const previewSize = 10_000

	if len(result.Content) <= overflowThreshold {
		return
	}
	cutoff := min(previewSize, len(result.Content))
	for cutoff > 0 && !utf8.RuneStart(result.Content[cutoff]) {
		cutoff--
	}
	preview := result.Content[:cutoff]
	persisted := false
	if err := m.services.Session.EnsureStore(m.env.CWD); err == nil && m.services.Session.ID() != "" {
		if err := m.services.Session.GetStore().PersistToolResult(m.services.Session.ID(), result.ToolCallID, result.Content); err == nil {
			persisted = true
		}
	}
	if persisted {
		result.Content = fmt.Sprintf("%s\n\n[Full output persisted to blobs/tool-result/%s/%s]", preview, m.services.Session.ID(), result.ToolCallID)
	} else {
		result.Content = fmt.Sprintf("%s\n\n[Output truncated from %d bytes — full content not persisted]", preview, len(result.Content))
	}
}
