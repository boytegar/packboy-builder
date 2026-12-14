package app

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestChatViewBodyHasNoScrollbarGlyphs ensures the conversation body returned
// by chatView.view is copy-clean: the scrollbar (│/▎) lives in its own widget,
// never appended to chat text. Selecting/copying chat content must not grab
// scrollbar characters.
func TestChatViewBodyHasNoScrollbarGlyphs(t *testing.T) {
	c := newTestChatView(20, 5)
	for i := 0; i < 60; i++ {
		c.appendBlock(blockLine(i))
	}
	// Force enough content to scroll so the bar would be needed.
	c.view("")
	if _, needed := c.scrollbarGeometry(); !needed {
		t.Fatalf("expected the scrollbar to be needed for overflowing content")
	}

	body := c.view("")
	if strings.Contains(body, "│") || strings.Contains(body, "▎") || strings.Contains(body, "▊") {
		t.Fatalf("chat body must be copy-clean but contains scrollbar glyphs:\n%q", body)
	}
}

func TestScrollbarWidgetRendersTwoByTwoThumb(t *testing.T) {
	for _, height := range []int{6, 1} {
		c := newTestChatView(20, height)
		c.view(strings.Repeat("line\n", 30))
		b, needed := c.scrollbarGeometry()
		wantThumbHeight := min(2, height)
		if !needed || b.trackHeight != height || b.thumbHeight != wantThumbHeight || b.thumbTop != height-wantThumbHeight {
			t.Fatalf("height %d: unexpected bottom geometry: %+v, needed = %t", height, b, needed)
		}
		lines := strings.Split(c.scrollbarWidget(scrollbarWidth), "\n")
		if len(lines) != height {
			t.Fatalf("got %d scrollbar rows, want %d", len(lines), height)
		}
		for i, line := range lines {
			if ansi.Strip(line) != "  " || (line != "  ") != (i >= b.thumbTop) {
				t.Fatalf("height %d, row %d: unexpected scrollbar cells %q", height, i, line)
			}
		}
	}
}

// TestScrollbarWidgetEmptyWhenContentFits verifies no scrollbar is rendered when
// the content fits within the viewport (nothing to scroll).
func TestScrollbarWidgetEmptyWhenContentFits(t *testing.T) {
	c := newTestChatView(20, 10)
	c.appendBlock("only a few lines\nfit here\n")
	c.view("")

	if _, needed := c.scrollbarGeometry(); needed {
		t.Fatal("scrollbar should not be needed when content fits")
	}
	if bar := c.scrollbarWidget(scrollbarWidth); bar != "" {
		t.Fatalf("scrollbarWidget must be empty when nothing to scroll, got:\n%q", bar)
	}
}

func TestScrollbarDragKeepsGrabRowAndReachesBothEnds(t *testing.T) {
	c := newTestChatView(20, 8)
	c.view(strings.Repeat("line\n", 80))
	b, _ := c.scrollbarGeometry()
	// Grab the lower row of the thumb while at the bottom.
	grabRow := b.thumbTop + 1
	c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbStart, row: grabRow})
	if c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbDrag, row: grabRow}) || c.scrollY != b.maxOffset {
		t.Fatal("drag moved the viewport without vertical pointer motion")
	}
	c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbDrag, row: grabRow - 1})
	moved, _ := c.scrollbarGeometry()
	if moved.thumbTop != b.thumbTop-1 {
		t.Fatalf("thumb top = %d, want %d after dragging one row", moved.thumbTop, b.thumbTop-1)
	}
	c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbDrag, row: 1})
	if c.scrollY != 0 || c.follow {
		t.Fatalf("top: scrollY = %d, follow = %t", c.scrollY, c.follow)
	}
	c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbDrag, row: grabRow})
	if c.scrollY != b.maxOffset || !c.follow {
		t.Fatalf("bottom: scrollY = %d, follow = %t", c.scrollY, c.follow)
	}
	c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbEnd})
	if c.onScrollbar(scrollbarJumpMsg{action: scrollbarThumbDrag, row: 1}) {
		t.Fatal("drag moved the viewport after release")
	}
}

func TestChatMouseUsesBothScrollbarColumnsAndSmallWheelSteps(t *testing.T) {
	var m model
	m.env.Width = 40
	onMouse := m.View().OnMouse
	for _, x := range []int{37, 38, 39, 40} {
		cmd := onMouse(tea.MouseClickMsg{X: x, Y: 1, Button: tea.MouseLeft})
		wantHit := x == 38 || x == 39
		if (cmd != nil) != wantHit {
			t.Fatalf("column %d: scrollbar hit = %t, want %t", x, cmd != nil, wantHit)
		}
		if wantHit && cmd() != (scrollbarJumpMsg{action: scrollbarThumbStart, row: 1}) {
			t.Fatalf("column %d: unexpected scrollbar command", x)
		}
	}
	for button, delta := range map[tea.MouseButton]int{tea.MouseWheelUp: 3, tea.MouseWheelDown: -3} {
		cmd := onMouse(tea.MouseWheelMsg{Button: button})
		if cmd == nil || cmd() != (scrollMsg{delta: delta}) {
			t.Fatalf("wheel button %v: expected scroll delta %d", button, delta)
		}
	}
}

// Regression: the viewport model used to embed the bar into chat text. This test
// pins the new contract by exercising the exact rendering path used at runtime
// (chatViewer with the real bubbles viewport, no manual buf swap) to make sure
// no scrollbar glyphs leak into the body even after the sync path runs.
func TestChatViewRealViewportBodyStaysCopyClean(t *testing.T) {
	c := chatViewer(20, 5)
	c.buf = viewport.New(viewport.WithWidth(20), viewport.WithHeight(5))
	c.buf.SoftWrap = false
	c.buf.MouseWheelEnabled = false
	c.follow = true

	for i := 0; i < 60; i++ {
		c.appendBlock(blockLine(i))
	}
	body := c.view("live-tail\n")
	if strings.ContainsAny(body, "│▎▊") {
		t.Fatalf("body leaked scrollbar glyphs through the real viewport path:\n%q", body)
	}
}
