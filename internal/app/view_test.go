package app

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/setting"
	"github.com/boytegar/packboy-builder/internal/subagent"
	"github.com/boytegar/packboy-builder/internal/todo"
	"github.com/boytegar/packboy-builder/internal/tool"
)

// The composer prints the "❭ " prompt once, on the first row, while inputCursor
// offsets the cursor by that prompt's width on every row. hangComposerRows is
// what keeps the two in step: without the gutter, wrapped and newline-split rows
// start at column 0 and the cursor floats two columns right of the text.
func TestComposerCursorAlignsWithEveryRow(t *testing.T) {
	const width = 80

	tests := []struct {
		name  string
		value string
	}{
		{"hard newline", "first line\nsecond"},
		{"soft wrap", strings.TrimSpace(strings.Repeat("ab/cd-ef ", 12))},
		{"cjk soft wrap", strings.Repeat("看看当前分支对 readme 的更改，", 6)},
		{"single row", "short"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &model{
				env:       env{Width: width, Height: 24, Ready: true},
				conv:      conv.NewModel(width),
				userInput: input.New("", width, nil, input.SelectorDeps{}),
			}
			m.userInput.Textarea.SetWidth(width - 4 - 2)
			m.userInput.Textarea.SetValue(tt.value)
			m.userInput.Textarea.CursorEnd()

			lines := strings.Split(m.renderInputView(), "\n")
			cursor := m.inputCursor(0)
			if cursor == nil {
				t.Fatal("composer reported no cursor")
			}
			if cursor.Position.Y != len(lines)-1 {
				t.Fatalf("cursor on row %d, but the value ends on row %d", cursor.Position.Y, len(lines)-1)
			}

			// The cursor sits at the end of the value, so it must land exactly
			// where the drawn row's text stops.
			row := strings.TrimRight(ansi.Strip(lines[cursor.Position.Y]), " ")
			if got := lipgloss.Width(row); got != cursor.Position.X {
				t.Fatalf("cursor at column %d, but row %q ends at column %d", cursor.Position.X, row, got)
			}

			// Every row has to fit the terminal, gutter included, or the
			// terminal rewraps the composer under the cursor.
			for i, line := range lines {
				if w := lipgloss.Width(line); w > width {
					t.Fatalf("row %d is %d columns wide, exceeds terminal width %d", i, w, width)
				}
			}
		})
	}
}

func TestTailLines(t *testing.T) {
	five := "L0\nL1\nL2\nL3\nL4"

	tests := []struct {
		name     string
		in       string
		maxLines int
		want     string
	}{
		{"no room drops content", five, 0, ""},
		{"negative room drops content", five, -3, ""},
		{"fewer lines than max returns input", "a\nb", 5, "a\nb"},
		{"exact fit returns input", five, 5, five},
		{"truncates to last N (latest)", five, 2, "L3\nL4"},
		{"single line cap keeps latest", five, 1, "L4"},
		{"empty string", "", 3, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tailLines(tt.in, tt.maxLines)
			if got != tt.want {
				t.Fatalf("tailLines(%q, %d) = %q, want %q", tt.in, tt.maxLines, got, tt.want)
			}
			// The result must never exceed maxLines rows when capping applies.
			if tt.maxLines > 0 {
				if n := strings.Count(got, "\n") + 1; n > tt.maxLines && got != tt.in {
					t.Fatalf("tailLines(%q, %d) returned %d lines, exceeds cap", tt.in, tt.maxLines, n)
				}
			}
		})
	}
}

// The managed frame must not be padded to the terminal height once content
// moves into native scrollback: full-height padding would inject a blank
// band between the conversation tail and the input separator, breaking the
// read as one continuous flow from committed scrollback down to the
// composer. With a short live tail the frame must be exactly chat+footer
// (well under terminal height), not chat+gap+footer (exactly height).
// A docked modal (Question / Approval) docks between the chat section and the
// footer input: the conversation stays visible above, the composer stays below
// (keyboard is routed to the modal, not the textarea). Previously the modal
// replaced the whole frame, leaving chat invisible and input gone — the UI
// "looked like its own thing, floating above".
func TestDockedModalKeepsChatAndFooter(t *testing.T) {
	const width, height = 80, 40
	m := &model{
		env:       env{Width: width, Height: height, Ready: true},
		conv:      conv.NewModel(width),
		userInput: input.New("", width, nil, input.SelectorDeps{}),
		services: services{
			Setting:  setting.Default(),
			LLM:      llm.Default(),
			Subagent: subagent.NewRegistry(),
			Tracker:  todo.NewStore(),
		},
	}
	m.userInput.Textarea.SetWidth(width - 4 - 2)

	// Give the conversation something visible in the live tail.
	m.conv.Messages = append(m.conv.Messages, core.ChatMessage{
		Role:    core.RoleAssistant,
		Content: "chat tail must stay visible",
	})

	// Show the question modal (docked overlay).
	m.conv.Modal.Question.Show(&tool.QuestionRequest{
		ID: "ask-1",
		Questions: []tool.Question{{
			Question: "Which version?",
			Header:   "Choose",
			Options: []tool.QuestionOption{
				{Label: "Patch"},
				{Label: "Minor"},
			},
		}},
	}, width)

	view, cursor := m.viewString()
	plain := ansi.Strip(view)

	// Footer (composer + status) must survive at the bottom.
	if !strings.Contains(plain, conv.InputPrompt) {
		t.Fatalf("docked modal frame must still include the composer prompt:\n%s", view)
	}

	// The modal body must appear between the chat content and the composer.
	chatIdx := strings.Index(plain, "chat tail must stay visible")
	modalIdx := strings.Index(plain, "Which version?")
	inputIdx := strings.Index(plain, conv.InputPrompt)
	if !(chatIdx >= 0 && modalIdx > chatIdx && inputIdx > modalIdx) {
		t.Fatalf("layout order must be chat < modal < input, got chat=%d modal=%d input=%d", chatIdx, modalIdx, inputIdx)
	}

	// Keyboard belongs to the modal — no textarea cursor.
	if cursor != nil {
		t.Fatal("docked modal frame must not emit a textarea cursor (modal owns the keyboard)")
	}

	// Frame still fits the terminal height (no overflow when chat + modal + footer
	// exceed available rows — chat truncates, footer pinned).
	lines := strings.Count(view, "\n") + 1
	if lines > height {
		t.Fatalf("docked modal frame is %d lines, exceeds terminal height %d", lines, height)
	}
}

func TestRenderNormalViewAnchorsFooterToTerminalBottom(t *testing.T) {
	const width, height = 80, 40
	m := &model{
		env:       env{Width: width, Height: height, Ready: true},
		conv:      conv.NewModel(width),
		chat:      chatViewer(width, height-7),
		userInput: input.New("", width, nil, input.SelectorDeps{}),
		services: services{
			Setting:  setting.Default(),
			LLM:      llm.Default(),
			Subagent: subagent.NewRegistry(),
			Tracker:  todo.NewStore(),
		},
	}
	m.userInput.Textarea.SetWidth(width - 4 - 2)

	separator := strings.Repeat("\u2500", width)
	view, _ := m.renderNormalView(separator, "")
	lines := strings.Count(view, "\n") + 1
	if lines != height {
		t.Fatalf("full-window frame is %d lines tall (terminal=%d); chat must fill the window above a pinned footer", lines, height)
	}
	// The footer (input + separator + status) is the last block of the frame,
	// so the composer always sits on the bottom rows.
	footer, _ := m.renderFooter(separator)
	if !strings.HasSuffix(view, footer) {
		t.Fatalf("full-window frame must end with the footer (input pinned bottom); footer = %q", footer)
	}
	// With a short live tail the chat viewport consumes the remaining rows.
	chatRows := lines - strings.Count(footer, "\n")
	if chatRows < 1 {
		t.Fatalf("no room for the chat viewport above the footer")
	}
}

func TestViewThrottlingDuringStreaming(t *testing.T) {
	const width = 80
	const height = 24
	m := &model{
		env:       env{Width: width, Height: height, Ready: true},
		conv:      conv.NewModel(width),
		userInput: input.New("", width, nil, input.SelectorDeps{}),
		services: services{
			Setting:  setting.Default(),
			LLM:      llm.Default(),
			Subagent: subagent.NewRegistry(),
			Tracker:  todo.NewStore(),
		},
	}
	m.userInput.Textarea.SetWidth(width - 4 - 2)

	m.conv.Stream.Active = true
	m.conv.Append(core.ChatMessage{Role: core.RoleAssistant, Content: "initial token"})

	v1, _ := m.viewString()
	if v1 == "" {
		t.Fatal("v1 should not be empty")
	}

	// Update content mid-stream without advancing time
	m.conv.AppendToLast(" extra token", "")

	// 2nd call immediately (< 50ms) must return cached v1
	v2, _ := m.viewString()
	if v2 != v1 {
		t.Errorf("v2 should equal cached v1 due to throttling")
	}

	// Bypassing throttle via forceViewRender
	m.forceViewRender = true
	v3, _ := m.viewString()
	if v3 == v1 {
		t.Errorf("v3 should be fresh after forceViewRender, but matched cached v1")
	}

	// Wait past streamRenderInterval (50ms)
	m.conv.AppendToLast(" another token", "")
	time.Sleep(streamRenderInterval + 10*time.Millisecond)

	v4, _ := m.viewString()
	if v4 == v3 {
		t.Errorf("v4 should be fresh after interval elapsed, but matched v3")
	}

	// When Stream.Active is false, throttling never kicks in
	m.conv.Stream.Active = false
	m.conv.AppendToLast(" final token", "")
	v5, _ := m.viewString()
	if v5 == v4 {
		t.Errorf("v5 should be fresh when stream is inactive, but matched v4")
	}
}
