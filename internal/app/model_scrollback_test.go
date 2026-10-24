package app

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/subagent"
	"github.com/boytegar/packboy-builder/internal/todo"
	"github.com/boytegar/packboy-builder/internal/tool/toolresult"
)

func flushTestModel(msg core.ChatMessage) *model {
	m := &model{env: env{Width: 80}, conv: conv.NewModel(80), chat: chatViewer(80, 24)}
	m.conv.Messages = []core.ChatMessage{msg}
	return m
}

// applyFlush runs the off-thread render Cmd that FlushStreamingBlocks kicked off
// and lands its result, mirroring the real render → handleFlushResult path
// so tests can assert the committed offsets the landing advances.
func applyFlush(t *testing.T, m *model, cmds []tea.Cmd) {
	t.Helper()
	if len(cmds) == 0 {
		t.Fatal("expected a flush render Cmd, got none")
	}
	msg := cmds[0]()
	br, ok := msg.(flushResultMsg)
	if !ok {
		t.Fatalf("flush Cmd returned %T, want flushResultMsg", msg)
	}
	m.handleFlushResult(br)
}

// The live welcome banner is visible from launch and tracks the model the user
// picks after launch — the regression behind #252, where the banner froze "no
// model selected" because it was committed to scrollback before any selection.
func TestLiveWelcomeTracksModelSelection(t *testing.T) {
	m := &model{env: env{Width: 80}, conv: conv.NewModel(80), welcomePending: true}

	// At launch, before a model is picked, the splash is already on screen.
	if got := m.liveWelcome(); !strings.Contains(got, "no model selected") {
		t.Fatalf("liveWelcome before selection = %q, want it to mention %q", got, "no model selected")
	}

	// Picking a model updates the live banner — it is not frozen.
	m.env.CurrentModel = &llm.CurrentModelInfo{ModelID: "claude-opus-4-8"}
	got := m.liveWelcome()
	if strings.Contains(got, "no model selected") {
		t.Fatalf("liveWelcome after selection still shows %q: %q", "no model selected", got)
	}
	if !strings.Contains(got, "claude-opus-4-8") {
		t.Fatalf("liveWelcome after selection = %q, want it to mention the picked model", got)
	}
}

// On the first commit the banner is frozen into scrollback with the selected
// model, and the live view stops drawing it (no duplicate).
func TestTakeWelcomeBannerFreezesAndClears(t *testing.T) {
	m := &model{env: env{Width: 80}, conv: conv.NewModel(80), welcomePending: true}
	m.env.CurrentModel = &llm.CurrentModelInfo{ModelID: "claude-opus-4-8"}

	banner := m.takeWelcomeBanner()
	if !strings.Contains(banner, "claude-opus-4-8") {
		t.Fatalf("frozen banner = %q, want it to mention the selected model", banner)
	}
	if m.welcomePending {
		t.Fatal("welcomePending should be cleared once the banner is frozen")
	}
	if got := m.liveWelcome(); got != "" {
		t.Fatalf("liveWelcome after freeze = %q, want \"\" (no duplicate in live view)", got)
	}
	if again := m.takeWelcomeBanner(); again != "" {
		t.Fatalf("takeWelcomeBanner is once-only, second call = %q", again)
	}
}

// A completed thinking paragraph (terminated by a blank line) commits to the
// viewport cache mid-stream, before any content arrives — reasoning no longer
// waits for the whole block to finish. The render runs off-thread; the
// committed offset advances only once it lands.
func TestFlushStreamingBlocksCommitsThinkingParagraph(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:     core.RoleAssistant,
		Thinking: "first paragraph of reasoning\n\n",
	})

	applyFlush(t, m, m.FlushStreamingBlocks())

	msg := m.conv.Messages[0]
	if msg.ThinkingCommittedLen != len(msg.Thinking) {
		t.Fatalf("ThinkingCommittedLen = %d, want %d", msg.ThinkingCommittedLen, len(msg.Thinking))
	}
	if !msg.ThinkingEmitted {
		t.Fatal("ThinkingEmitted should be set after the first thinking block commits")
	}
	if m.flush.rendering {
		t.Fatal("flush.rendering should clear once the render has landed")
	}
	if len(m.chat.renderedBlocks) != 1 {
		t.Fatalf("viewport cache blocks = %d, want 1 (the committed thinking block)",
			len(m.chat.renderedBlocks))
	}
	if !strings.Contains(m.chat.renderedBlocks[0], "first paragraph of reasoning") {
		t.Fatalf("viewport cache block = %q, want reasoning text", m.chat.renderedBlocks[0])
	}
}

func TestScrollbackPhysicalLinesMatchBubbleTeaAccounting(t *testing.T) {
	tests := []struct {
		name    string
		content string
		width   int
		rows    int
		plain   string
	}{
		{name: "ANSI styling", content: "\x1b[31mred\x1b[0m", width: 4, rows: 1, plain: "red"},
		{name: "soft wrap", content: "abcde", width: 4, rows: 2, plain: "abcd\ne"},
		{name: "exact-width wrap", content: "abcdefgh", width: 4, rows: 3, plain: "abcd\nefgh\n"},
		{name: "wide graphemes", content: "界界界", width: 4, rows: 2, plain: "界界\n界"},
		{name: "emoji graphemes", content: "🏳️‍🌈🏳️‍🌈🏳️‍🌈", width: 4, rows: 2, plain: "🏳️‍🌈🏳️‍🌈\n🏳️‍🌈"},
		{name: "trailing newline", content: "a\n", width: 4, rows: 2, plain: "a\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := scrollbackPhysicalLines(tt.content, tt.width)
			if len(lines) != tt.rows {
				t.Fatalf("physical rows = %d, want %d", len(lines), tt.rows)
			}
			if plain := ansi.Strip(renderScrollbackLines(lines)); plain != tt.plain {
				t.Fatalf("rendered physical lines = %q, want %q", plain, tt.plain)
			}
		})
	}
}

func TestConsecutiveToolCommitsAppendToViewportCacheInOrder(t *testing.T) {
	m := &model{
		env:       env{Width: 100, Height: 24},
		conv:      conv.NewModel(100),
		chat:      chatViewer(100, 20),
		userInput: input.New("", 100, nil, input.SelectorDeps{}),
		services: services{
			Subagent: subagent.NewRegistry(),
			Tracker:  todo.NewStore(),
		},
	}

	bashCall := core.ToolCall{ID: "bash-1", Name: "Bash", Input: `{"command":"git status"}`}
	m.conv.Messages = append(m.conv.Messages,
		core.ChatMessage{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{bashCall}},
		core.ChatMessage{Role: core.RoleUser, Expanded: true, ToolResult: &core.ToolResult{
			ToolCallID: bashCall.ID,
			ToolName:   "Bash",
			Content:    "BASH_RESULT_SENTINEL",
		}},
	)
	m.CommitMessages() // appends the Bash block to the viewport cache

	editCall := core.ToolCall{ID: "edit-1", Name: "Edit", Input: `{"file_path":"main.go","old_string":"old","new_string":"EDIT_RESULT_SENTINEL"}`}
	m.conv.Messages = append(m.conv.Messages,
		core.ChatMessage{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{editCall}},
		core.ChatMessage{Role: core.RoleUser, ToolResult: &core.ToolResult{
			ToolCallID: editCall.ID,
			ToolName:   "Edit",
			Content:    "Edited main.go",
			Details: toolresult.FileChangeDetails{
				Path:         "main.go",
				EditCount:    1,
				AddedLines:   1,
				RemovedLines: 1,
				UnifiedDiff:  "@@ -1 +1 @@\n-old\n+EDIT_RESULT_SENTINEL",
			},
		}},
	)
	m.CommitMessages() // appends the Edit block after the Bash block

	cache := strings.Join(m.chat.renderedBlocks, "\n")
	// Both results land exactly once, in commit order.
	for _, result := range []string{"BASH_RESULT_SENTINEL", "EDIT_RESULT_SENTINEL"} {
		if count := strings.Count(cache, result); count != 1 {
			t.Fatalf("viewport cache count for %q = %d, want 1: %q", result, count, cache)
		}
	}
	// Committed results never appear in the live tail (renderChatSection).
	liveFrame := "LIVE_EDIT_ACTIVITY\n" + strings.Repeat("\n", 12) + "INPUT_SENTINEL\nFOOTER_SENTINEL"
	managed := m.renderChatSection(liveFrame, "")
	for _, committed := range []string{"BASH_RESULT_SENTINEL", "EDIT_RESULT_SENTINEL"} {
		if strings.Contains(managed, committed) {
			t.Fatalf("live chat section contains committed result %q: %q", committed, managed)
		}
	}
	for _, live := range []string{"INPUT_SENTINEL", "FOOTER_SENTINEL"} {
		if !strings.Contains(managed, live) {
			t.Fatalf("live chat section should retain live marker %q: %q", live, managed)
		}
	}
}

// The still-streaming trailing paragraph (no terminating blank line) stays in
// the live view until it completes — exactly like content's trailing block.
func TestFlushStreamingBlocksHoldsIncompleteThinking(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:     core.RoleAssistant,
		Thinking: "still streaming this paragraph",
	})

	if cmds := m.FlushStreamingBlocks(); cmds != nil {
		t.Fatal("an incomplete thinking paragraph must stay in the live view")
	}
	if got := m.conv.Messages[0].ThinkingCommittedLen; got != 0 {
		t.Fatalf("ThinkingCommittedLen = %d, want 0 (nothing committed)", got)
	}
}

// When content starts — the reliable "reasoning done" signal — thinking's
// trailing paragraph is flushed too, so nothing reasoning-side lingers.
func TestFlushStreamingBlocksFlushesTrailingThinkingOnContent(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:     core.RoleAssistant,
		Thinking: "reasoning with no trailing blank line",
		Content:  "Here",
	})

	applyFlush(t, m, m.FlushStreamingBlocks())

	msg := m.conv.Messages[0]
	if msg.ThinkingCommittedLen != len(msg.Thinking) {
		t.Fatalf("thinking should be fully committed once content starts, got %d/%d",
			msg.ThinkingCommittedLen, len(msg.Thinking))
	}
}

func TestFlushStreamingBlocksMultiParagraphThinkingCapsAt7Lines(t *testing.T) {
	var paragraphs []string
	for p := 1; p <= 5; p++ {
		paragraphs = append(paragraphs, fmt.Sprintf("paragraph %d line a\nparagraph %d line b", p, p))
	}
	thinking := strings.Join(paragraphs, "\n\n")

	m := flushTestModel(core.ChatMessage{
		Role:     core.RoleAssistant,
		Thinking: thinking,
		Content:  "Here is answer",
	})

	applyFlush(t, m, m.FlushStreamingBlocks())

	if len(m.chat.renderedBlocks) < 1 {
		t.Fatal("expected at least 1 committed block in chat")
	}
	foundHint := false
	for _, block := range m.chat.renderedBlocks {
		if strings.Contains(block, "ctrl+o to expand") {
			foundHint = true
			break
		}
	}
	if !foundHint {
		t.Fatalf("expected committed thinking block to be capped at 7 lines with ctrl+o hint, got blocks:\n%v", m.chat.renderedBlocks)
	}
}

// Only one block render is in flight at a time: while one is rendering off-
// thread, a second flush is suppressed so the scrollback Printlns stay ordered.
func TestFlushStreamingBlocksGatesWhileRendering(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:    core.RoleAssistant,
		Content: "first block\n\nsecond block\n\n",
	})

	if cmds := m.FlushStreamingBlocks(); len(cmds) == 0 {
		t.Fatal("the first completed block should start a render")
	}
	if !m.flush.rendering {
		t.Fatal("flush.rendering should latch while a render is in flight")
	}
	if cmds := m.FlushStreamingBlocks(); cmds != nil {
		t.Fatal("a second flush must be suppressed while one render is in flight")
	}
}

// A render that lands after its row was already committed whole (turn-end or
// cancel commits the remainder, in-flight block included) is dropped — no
// duplicate Println, and flush.rendering still clears.
func TestHandleFlushResultDiscardsCommittedRow(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:    core.RoleAssistant,
		Content: "a block\n\n",
	})

	cmds := m.FlushStreamingBlocks()
	if len(cmds) == 0 {
		t.Fatal("expected a render Cmd")
	}
	br, ok := cmds[0]().(flushResultMsg)
	if !ok {
		t.Fatal("flush Cmd did not return a flushResultMsg")
	}

	// The row got committed to scrollback before the render landed.
	m.conv.CommittedCount = 1
	if cmd := m.handleFlushResult(br); cmd != nil {
		t.Fatal("a render for an already-committed row must be discarded (no Println)")
	}
	if m.flush.rendering {
		t.Fatal("flush.rendering must clear even when the render is discarded")
	}
}

// A render that lands after its row was dropped and replaced by a retry's fresh
// row (new message ID) is dropped rather than corrupting the new row's offsets.
func TestHandleFlushResultDiscardsReplacedRow(t *testing.T) {
	m := flushTestModel(core.ChatMessage{
		Role:    core.RoleAssistant,
		ID:      "old",
		Content: "a block\n\n",
	})

	cmds := m.FlushStreamingBlocks()
	if len(cmds) == 0 {
		t.Fatal("expected a render Cmd")
	}
	br := cmds[0]().(flushResultMsg)

	// Retry dropped the streaming row and appended a fresh one (new ID).
	m.conv.Messages[0] = core.ChatMessage{Role: core.RoleAssistant, ID: "new", Content: "retried"}
	if cmd := m.handleFlushResult(br); cmd != nil {
		t.Fatal("a render for a replaced row must be discarded")
	}
	if got := m.conv.Messages[0].ContentCommittedLen; got != 0 {
		t.Fatalf("the fresh row's ContentCommittedLen = %d, want 0 (stale render must not advance it)", got)
	}
}
