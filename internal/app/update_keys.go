// Keyboard handling: routes a tea.KeyMsg first to the active overlay (modal
// or slash-command picker, via activeOverlay), then to image/suggestion/queue
// overlays, then to the textarea-level shortcuts (Ctrl+C/D/L/E/O, Tab, Enter,
// etc.). Also owns the Ctrl+O double-tap detection and the per-keystroke
// thinking-effort cycle.
package app

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/boytegar/packboy-builder/internal/app/kit"
	"github.com/boytegar/packboy-builder/internal/app/kit/suggest"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/tool"
)

const ctrlODoubleTapWindow = 300 * time.Millisecond

type ctrlOSingleTickMsg struct{}

// routeKeypress is the priority dispatcher for tea.KeyMsg. A keypress
// flows through these layers in order; the first one that claims it wins:
//
//  1. activeOverlay            — any open modal or slash-command picker
//  2. HandleImageSelectKey     — image picker overlay inside textarea
//  3. HandleSuggestionKey      — prompt-suggestion overlay inside textarea
//  4. HandleQueueSelectKey     — queue-navigation mode inside textarea
//  5. handleTextareaShortcut   — Ctrl-shortcuts + Tab/Enter/history
//
// Returns (cmd, true) if any layer consumed the key. Falling off the end
// means "let the textarea consume it as text" — that's handled in
// updateTextarea, not here.
func (m *model) routeKeypress(msg tea.KeyMsg) (tea.Cmd, bool) {
	if ov, ok := m.activeOverlay(); ok {
		return ov.HandleKeypress(msg), true
	}

	if c, ok := m.userInput.HandleImageSelectKey(msg); ok {
		return c, ok
	}
	if msg.String() == "enter" && m.userInput.Queue.SelectIdx < 0 {
		// Enter submits a slash selection without inserting it in the composer.
		// Tab and @ mentions still use the regular completion path.
		suggestions := &m.userInput.Suggestions
		if suggestions.IsVisible() && suggestions.GetSuggestionType() != suggest.TypeFile {
			raw := strings.TrimSpace(m.userInput.FullValue())
			if selected := suggestions.GetSelected(); selected != "" {
				if !strings.ContainsAny(raw, " \t\r\n") {
					raw = selected
				}
				return m.submitInput(raw), true
			}
		}
	}
	if c, ok := m.userInput.HandleSuggestionKey(msg); ok {
		return c, ok
	}
	if c, ok := m.userInput.HandleQueueSelectKey(msg); ok {
		// Leaving queue-edit mode releases a drain that was held while the
		// head item was under edit (see drainTurnQueues): if the agent went
		// idle in the meantime, dispatch the queue now.
		if m.userInput.Queue.SelectIdx < 0 && !m.conv.Stream.Active {
			if drain := m.drainInputQueueWhileIdle(); drain != nil {
				return tea.Batch(c, drain), true
			}
		}
		return c, ok
	}

	// Status-panel horizontal pan. Only active while the startup status panel
	// is shown (fresh session, no committed messages). Shift←/Shift→ pan the
	// clipped four-column overview when the terminal is too narrow. Claimed
	// before the textarea so the arrows don't move the prompt cursor.
	if m.statusPanelVisible() {
		if c, ok := m.handleStatusPanelScroll(msg); ok {
			return c, ok
		}
	}

	// Chat viewport scroll keys (PgUp/PgDn/End). Claimed before the textarea so
	// they scroll the conversation instead of moving the prompt cursor. Only
	// when the chat viewport exists (normal mode).
	if m.chat != nil {
		if c, ok := m.handleChatScrollKey(msg); ok {
			return c, ok
		}
	}

	return m.handleTextareaShortcut(msg)
}

// handleChatScrollKey routes PgUp/PgDn/End to the chat viewport scroll state.
// Returns (cmd, true) when the key was a chat-scroll key.
func (m *model) handleChatScrollKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "pgup":
		return m.scrollChat(scrollStep), true
	case "pgdown":
		return m.scrollChat(-scrollStep), true
	case "end":
		return func() tea.Msg { return followMsg{} }, true
	}
	return nil, false
}

// scrollChat packages a chat scroll delta into a scrollMsg for the Update loop.
func (m *model) scrollChat(delta int) tea.Cmd {
	return func() tea.Msg { return scrollMsg{delta: delta} }
}

// statusPanelVisible reports whether the startup status panel currently owns a
// horizontally-scrollable view — i.e. the session is fresh (no committed
// messages) and the panel actually rendered last frame.
func (m model) statusPanelVisible() bool {
	return m.welcomePending && m.conv.CommittedCount == 0
}

// handleStatusPanelScroll pans the startup status panel horizontally with
// Shift←/Shift→ (scroll step = one column would be tedious; use a quarter of
// the viewport, at least one full column). Returns (cmd, true) on a handled
// key. left/right/=handled keys are intentionally not bound, so bare arrow keys
// keep their textarea meaning.
func (m model) handleStatusPanelScroll(msg tea.KeyMsg) (tea.Cmd, bool) {
	if msg.Key().Mod != tea.ModShift {
		return nil, false
	}
	var delta int
	switch msg.Key().Code {
	case tea.KeyRight:
		delta = 1
	case tea.KeyLeft:
		delta = -1
	default:
		return nil, false
	}
	m.statusPanelScrollX += delta * statusPanelScrollStep(m.env.Width)
	if m.statusPanelScrollX < 0 {
		m.statusPanelScrollX = 0
	}
	return nil, true
}

// statusPanelScrollStep is the horizontal pan distance in columns — a quarter
// of the visible viewport, at least one.
func statusPanelScrollStep(viewport int) int {
	s := viewport / 4
	if s < 1 {
		return 1
	}
	return s
}

// handleTextareaShortcut handles keys that target the textarea itself:
// Ctrl-shortcuts (C/D/L/E/O/U/V/Y/T), Tab, Shift+Tab, Enter, Esc, and
// arrow-key history navigation. Returns (cmd, true) if the key was a
// recognized shortcut, (nil, false) to let the rune fall through to
// updateTextarea as plain text input.
func (m *model) handleTextareaShortcut(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "tab":
		if agentCount := len(m.agentCallIDs()); agentCount > 0 {
			m.conv.AgentFocused = true
			m.conv.AgentFocus = (m.conv.AgentFocus + 1) % agentCount
			return nil, true
		}
		if m.userInput.PromptSuggestion.Text != "" && m.userInput.Textarea.Value() == "" {
			m.userInput.Textarea.SetValue(m.userInput.PromptSuggestion.Text)
			m.userInput.Textarea.CursorEnd()
			m.userInput.PromptSuggestion.Clear()
			return nil, true
		}

	case "shift+tab":
		if agentCount := len(m.agentCallIDs()); agentCount > 0 {
			m.conv.AgentFocused = true
			m.conv.AgentFocus = (m.conv.AgentFocus - 1 + agentCount) % agentCount
			return nil, true
		}
		if !m.conv.Stream.Active && !m.userInput.Approval.IsActive() &&
			!m.conv.Modal.Question.IsActive() &&
			!m.userInput.Provider.Selector.IsActive() && !m.userInput.Suggestions.IsVisible() {
			return m.cycleOperationMode(), true
		}

	case "ctrl+t":
		return m.cycleThinkingEffort(), true

	case "alt+t", "alt+T":
		m.conv.ShowTasks = !m.conv.ShowTasks
		return nil, true

	case "ctrl+o":
		return m.handleCtrlO(), true

	case "ctrl+e":
		return m.expandCollapseAll(), true

	case "ctrl+x":
		return nil, false

	case "ctrl+u":
		if m.userInput.Queue.Len() > 0 {
			if m.userInput.Queue.SelectIdx >= 0 {
				// Mid-edit: return the pre-edit stash to the textarea before
				// wiping the queue out from under the edit session.
				m.userInput.ExitQueueSelection()
			}
			m.userInput.Queue.Clear()
			return nil, true
		}
		return nil, false

	case "ctrl+v", "ctrl+y":
		return m.pasteImageFromClipboard()

	case "ctrl+c":
		if m.userInput.Textarea.Value() != "" {
			m.userInput.Reset()
			m.userInput.History.Index = -1
			m.userInput.LastCtrlC = time.Time{}
			return nil, true
		}
		if m.conv.Stream.Active {
			m.userInput.LastCtrlC = time.Time{}
			return m.handleStreamCancel(), true
		}
		now := time.Now()
		if !m.userInput.LastCtrlC.IsZero() && now.Sub(m.userInput.LastCtrlC) < 1*time.Second {
			return m.QuitWithCancel()
		}
		if len(m.conv.Messages) == 0 {
			m.userInput.LastCtrlC = time.Time{}
			return m.QuitWithCancel()
		}
		m.userInput.LastCtrlC = now
		_, cmd, _ := m.executeCommand(context.Background(), "/new")
		return cmd, true

	case "ctrl+d":
		if m.userInput.Textarea.Value() != "" {
			return nil, false
		}
		return m.QuitWithCancel()

	case "ctrl+l":
		_, cmd, _ := m.executeCommand(context.Background(), "/clear")
		return cmd, true

	case "esc":
		if m.userInput.PromptSuggestion.Text != "" {
			m.userInput.PromptSuggestion.Clear()
			return nil, true
		}
		if m.userInput.Suggestions.IsVisible() {
			m.userInput.Suggestions.Hide()
			return nil, true
		}
		if m.conv.Stream.Active {
			return m.handleStreamCancel(), true
		}
		return nil, true

	case "up":
		if m.userInput.Textarea.Line() == 0 {
			if m.userInput.Queue.Len() > 0 {
				m.userInput.EnterQueueSelection()
				return nil, true
			}
			m.userInput.HistoryUp()
			return nil, true
		}

	case "down":
		lines := strings.Count(m.userInput.Textarea.Value(), "\n")
		if m.userInput.Textarea.Line() == lines {
			if m.userInput.Queue.Len() > 0 {
				m.userInput.EnterQueueSelection()
				return nil, true
			}
			m.userInput.HistoryDown()
			return nil, true
		}

	case "enter":
		if m.conv.AgentFocused && len(m.agentCallIDs()) > 0 {
			m.toggleFocusedAgent()
			return nil, true
		}
		return m.handleSubmit(), true
	}
	// Newline keys deliberately fall through to the textarea, which owns them
	// via KeyMap.InsertNewline — see newTextarea.

	return nil, false
}

func (m *model) cycleThinkingEffort() tea.Cmd {
	current := m.env.EffectiveThinkingEffort()
	next, ok := llm.NextThinkingEffortForModel(m.env.LLMProvider, m.env.store, m.env.CurrentModel, current)
	if !ok {
		token := m.userInput.Provider.SetStatusMessage("reasoning is not supported by this provider")
		return kit.StatusTimer(3*time.Second, token)
	}

	m.env.SetThinkingEffort(next)
	return nil
}

func (m *model) toggleFocusedAgent() {
	ids := m.agentCallIDs()
	if len(ids) == 0 {
		return
	}
	idx := m.conv.AgentFocus
	if idx < 0 || idx >= len(ids) {
		idx = 0
		m.conv.AgentFocus = idx
	}
	id := ids[idx]
	if m.conv.AgentAccordion == nil {
		m.conv.AgentAccordion = make(map[string]bool)
	}
	m.conv.AgentAccordion[id] = !m.conv.AgentAccordion[id]
	m.reflowCommitted()
}

func (m *model) agentCallIDs() []string {
	var ids []string
	for _, msg := range m.conv.Messages {
		for _, call := range msg.ToolCalls {
			if tool.IsAgentToolName(call.Name) {
				ids = append(ids, call.ID)
			}
		}
	}
	return ids
}

func (m *model) handleCtrlO() tea.Cmd {
	if m.userInput.Approval.IsActive() {
		m.userInput.Approval.TogglePreview()
		return nil
	}

	now := time.Now()
	if !m.userInput.LastCtrlO.IsZero() && now.Sub(m.userInput.LastCtrlO) < ctrlODoubleTapWindow {
		m.userInput.LastCtrlO = time.Time{}
		return m.expandCollapseAll()
	}

	m.userInput.LastCtrlO = now
	return tea.Tick(ctrlODoubleTapWindow, func(time.Time) tea.Msg {
		return ctrlOSingleTickMsg{}
	})
}

func (m *model) handleCtrlOSingleTick() tea.Cmd {
	if m.userInput.LastCtrlO.IsZero() {
		return nil
	}
	m.userInput.LastCtrlO = time.Time{}
	m.conv.ToggleMostRecentExpandable()
	m.reflowCommitted()
	return nil
}

func (m *model) expandCollapseAll() tea.Cmd {
	m.conv.ToggleAllExpandable()
	m.reflowCommitted()
	return nil
}
