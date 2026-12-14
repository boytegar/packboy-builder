// Viewport chat rendering state: the conversation render cache and the
// follow/scroll machinery that drive the alt-screen chat viewport.
//
// The terminal now runs in full-window (alt-screen) mode (see view.go).
// Every message — committed and live — renders into one in-app viewport
// (charm.land/bubbles/v2/viewport) that fills the window above the input.
// This file owns the render cache (renderedBlocks), the follow state,
// the user-scroll offset, and the small message protocol (scrollMsg /
// followMsg) that routes wheel/PageUp/PageDown into the model's single
// Update loop, avoiding cross-thread state mutation.
//
// The previous scrollback architecture (tea.Println + insertAbove +
// pendingPrints FIFO) is gone; the text that formerly moved into native
// scrollback now appends to renderedBlocks and the viewport re-slices on
// every frame. Nothing in this file talks to the terminal.
package app

import (
	"strings"

	"charm.land/bubbles/v2/viewport"

	"github.com/boytegar/packboy-builder/internal/app/kit"
)

const (
	scrollStep      = 12 // PgUp/PgDn
	wheelScrollStep = 3  // rows per mouse wheel event
)

// chatMaxLinesDefault caps the rendered conversation scrollback kept in the
// chat viewport, in physical terminal lines (at the current width). Once the
// committed blocks plus the live tail exceed it, the oldest lines are dropped
// from the viewport so a long session doesn't grow it without bound — keeping
// the scrollbar thumb usable and scroll length short. Dropped lines are not
// recoverable in the viewport; the full transcript still lives in session
// persistence.
const chatMaxLinesDefault = 500

// scrollMsg is sent by the OnMouse wheel handler (which runs on the event
// loop) into the regular Update loop. The handler never mutates model
// state; it only packages the wheel delta. Update applies the delta to
// the model-owned scroll offset and unfollows the chat.
type scrollMsg struct{ delta int }

// followMsg forces the chat back into follow mode (scroll to bottom).
type followMsg struct{}

// scrollbarAction describes pointer interactions with the right gutter.
type scrollbarAction int

const (
	scrollbarThumbStart scrollbarAction = iota // press on the thumb or track
	scrollbarThumbDrag                         // motion while dragging
	scrollbarThumbEnd                          // release the thumb
)

// scrollbarJumpMsg is sent by the OnMouse press/drag handler for a pointer
// event on the scrollbar gutter; it carries a logical action plus (for a drag)
// the pointer row so Update can map it to a scroll position.
type scrollbarJumpMsg struct {
	action scrollbarAction
	row    int // viewport-relative pointer row for thumb drags
}

// chatView is the model-owned render cache + scroll controller behind the
// chat viewport. It is a pointer on the model (like flushState) because
// the model is copied by value on every Update; the pointer is the only
// thing that survives.
type chatView struct {
	buf viewport.Model
	// renderedBlocks caches one rendered block (ANSI + trailing newline)
	// per conversation row index, so rendering is incremental: only the
	// live tail re-renders per frame, and the viewport content is one
	// join over cached strings — committed rows are never re-parsed.
	renderedBlocks []string
	// dirty marks renderedBlocks appended since the last SetContent.
	dirty bool
	// sizeDirty is set when the terminal size changed and the viewport
	// content must be re-flowed at the new width.
	sizeDirty bool

	// follow pins the view to the bottom. True by default. Any upward
	// user scroll (wheel or PgUp) clears it and the “▼ Scroll to bottom
	// (End)” banner appears; End or followMsg re-pins it.
	follow bool
	// scrollY is the viewport Y offset while !follow, owned by the model
	// so the wheel handler can nudge it without touching viewport state
	// from the event loop, and so Update can react to content growth
	// without fighting the viewport.
	scrollY int
	// lastLive is the live-tail string rendered into the viewport last frame.
	// Following, the live tail changes every frame (spinners, streaming,
	// tracker) without setting dirty, so this fingerprint tells ensureSynced a
	// content change occurred without a full SetContent re-parse when nothing
	// visible changed. The offset must re-pin to the true bottom whenever the
	// tail grows — otherwise a wheel-up after arriving at the bottom captures a
	// stale yOffset and starts scrolling mid-screen.
	lastLive string
	// height is the chat pane height in rows; set on resize and used by
	// the banner logic (whether it has room to overlap content).
	height int
	// maxLines caps the rendered scrollback in physical lines (see
	// chatMaxLinesDefault). 0 disables the cap.
	maxLines int
	// dragOffset is the row within the thumb where it was grabbed, or -1
	// when not dragging. dragRow is the last pointer row handled.
	dragOffset int
	dragRow    int
}

// chatViewer wires the initial viewport with auto-follow on.
func chatViewer(width, height int) *chatView {
	vp := viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
	vp.SoftWrap = false          // blocks are already wrapped to Width at render time
	vp.MouseWheelEnabled = false // wheel flows through scrollMsg into Update
	return &chatView{
		buf:        vp,
		follow:     true,
		height:     height,
		maxLines:   chatMaxLinesDefault,
		dragOffset: -1,
		sizeDirty:  true, // first render must flush the live tail into the viewport
	}
}

// syncSizeIfNeeded re-sizes the viewport when the terminal size changed. The
// content re-flow (SetContent at the new width) happens on the next frame in
// ensureSynced, so the live tail (re-rendered per frame) is included too.
// Cheap when nothing changed: early return.
func (c *chatView) syncSizeIfNeeded(width, height int) {
	if c == nil {
		return
	}
	if c.buf.Width() == width && c.buf.Height() == height && !c.sizeDirty {
		return
	}
	c.height = height
	c.buf.SetWidth(width)
	c.buf.SetHeight(height)
	c.sizeDirty = true
}

// view returns only the conversation body. The scrollbar is a separate widget.
func (c *chatView) view(live string) string {
	if c == nil {
		return live
	}
	c.ensureSynced(live)
	return c.buf.View()
}

const (
	scrollbarWidth  = 2
	scrollbarHeight = 2
)

type scrollbarLayout struct {
	thumbTop, thumbHeight, trackHeight, maxOffset int
}

func (b scrollbarLayout) travel() int { return b.trackHeight - b.thumbHeight }

func (c *chatView) scrollbarGeometry() (scrollbarLayout, bool) {
	if c == nil || c.buf.Height() <= 0 {
		return scrollbarLayout{}, false
	}
	trackHeight := c.buf.Height()
	maxOffset := c.buf.TotalLineCount() - trackHeight
	if maxOffset <= 0 {
		return scrollbarLayout{}, false
	}
	b := scrollbarLayout{
		thumbHeight: min(scrollbarHeight, trackHeight),
		trackHeight: trackHeight,
		maxOffset:   maxOffset,
	}
	b.thumbTop = min(max(c.buf.YOffset(), 0), maxOffset) * b.travel() / maxOffset
	return b, true
}

// scrollbarWidget draws an accent-colored thumb in a separate gutter. Both
// the track and the thumb use spaces so native selection picks up no glyphs.
func (c *chatView) scrollbarWidget(width int) string {
	b, needed := c.scrollbarGeometry()
	if !needed || width <= 0 {
		return ""
	}
	blank := strings.Repeat(" ", width)
	thumb := kit.FocusBarStyle().Background(kit.CurrentTheme.Focus).Render(blank)
	rows := make([]string, b.trackHeight)
	for row := range rows {
		rows[row] = blank
		if row >= b.thumbTop && row < b.thumbTop+b.thumbHeight {
			rows[row] = thumb
		}
	}
	return strings.Join(rows, "\n")
}

// scrolledUp reports whether the chat is currently scrolled back from the
// bottom (not following). renderFooter uses it to draw the "▼ Scroll to
// bottom (End)" banner on its own row above the separator.
func (c *chatView) scrolledUp() bool {
	return c != nil && !c.follow
}

// syncSize pushes the current terminal size into the viewport and recomputes
// the scroll bounds. It never resets follow or the user's scroll position.
func (c *chatView) fullContent(live string) string {
	blocks := c.renderedBlocks
	if c.maxLines > 0 {
		totalLines := strings.Count(live, "\n") + 1
		startIdx := 0
		for i := len(blocks) - 1; i >= 0; i-- {
			linesInBlock := strings.Count(blocks[i], "\n")
			if totalLines+linesInBlock > c.maxLines && i < len(blocks)-1 {
				startIdx = i + 1
				break
			}
			totalLines += linesInBlock
		}
		blocks = blocks[startIdx:]
	}
	var sb strings.Builder
	sb.Grow(len(blocks)*24 + len(live))
	for _, block := range blocks {
		sb.WriteString(block)
	}
	sb.WriteString(live)
	return sb.String()
}

// appendBlock adds one completed rendered block to the cache and marks the
// cache dirty so the next frame resyncs the viewport. Used by the commit
// pipeline (renderSnapshotResult / commit all) instead of tea.Println.
func (c *chatView) appendBlock(block string) {
	if c == nil || block == "" {
		return
	}
	c.renderedBlocks = append(c.renderedBlocks, block)
	c.dirty = true
}

// ensureSynced pushes the cached content into the viewport if the block cache
// changed since the last push. Follow mode re-pins to bottom so streaming
// commits scroll the view forward; otherwise the user's offset is preserved.
//
// The live tail (spinners, streaming chunks, tracker) grows every frame without
// setting dirty, so a pure "dirty or return" check leaves yOffset frozen at a
// half-grown bottom. While following, any live-tail change is detected by
// fingerprint (lastLive != current) and triggers just a re-pin to the true
// bottom + a SetContent — that is the fix for "at the bottom yet wheel-up
// starts from mid-screen". SetContent is skipped entirely when nothing visible
// changed (static frame). Away from follow the user's offset is preserved.
func (c *chatView) ensureSynced(live string) {
	if c == nil {
		return
	}
	if c.follow && !c.dirty && !c.sizeDirty {
		// Live tail changed without a dirty commit (spinners / streaming /
		// tracker). Re-pin to the true bottom so a wheel-up that exits follow
		// anchors to the real content height, not a stale yOffset.
		if live != c.lastLive {
			c.lastLive = live
			c.buf.SetContent(c.truncate(c.fullContent(live)))
			c.buf.GotoBottom()
			c.scrollY = c.buf.YOffset()
		}
		return
	}
	if !c.dirty && !c.sizeDirty {
		return
	}
	c.dirty = false
	c.sizeDirty = false
	c.lastLive = live
	c.buf.SetContent(c.truncate(c.fullContent(live)))
	if c.follow {
		c.buf.GotoBottom()
		c.scrollY = c.buf.YOffset()
	} else {
		c.buf.SetYOffset(c.scrollY)
		c.scrollY = c.buf.YOffset() // read back the clamp
		// Guard: the truncation may have swept the user's scroll position away.
		// Clamp back into range so the next wheel notch doesn't jump.
		maxScroll := max(0, c.buf.TotalLineCount()-c.buf.Height())
		if c.scrollY > maxScroll {
			c.scrollY = maxScroll
			c.buf.SetYOffset(c.scrollY)
		}
	}
}

// truncate drops the oldest lines of s so it stays within the maxLines budget
// (committed blocks plus the live tail), preserving the newest content. A no-
// op at the heightless cache size.
func (c *chatView) truncate(s string) string {
	if c == nil || c.maxLines <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= c.maxLines {
		return s
	}
	// Cut at a block boundary — don't slice a message mid-line.
	// Blocks end with "\n\n"; dropping oldest full blocks is safest.
	// Find the first good cut: skip past the excess lines plus any line that
	// continues a block (heuristic: cut only at a line that starts a new
	// block, i.e. following an empty line). If no clean boundary, cut raw.
	excess := len(lines) - c.maxLines
	cut := excess
	limit := min(len(lines)-1, excess+15)
	for i := excess; i <= limit; i++ {
		if lines[i] == "" {
			cut = i + 1
			break
		}
	}
	if cut <= 0 || cut >= len(lines) {
		cut = excess
	}
	return strings.Join(lines[cut:], "\n")
}

// rebuildCache replaces the committed-block cache wholesale (used by the
// resize reflow, where every committed message re-renders at the new width)
// and marks the viewport dirty for the next frame.
func (c *chatView) rebuildCache(blocks []string) {
	if c == nil {
		return
	}
	c.renderedBlocks = blocks
	c.dirty = true
}

// resetCache drops every cached committed block and the follow position so the
// next frame renders only the live tail (used by /new: the conversation is
// cleared but the committed-block cache would otherwise keep showing stale
// content, and the old viewport frame could compare equal and be skipped by
// the renderer — leaving a blank screen).
func (c *chatView) resetCache() {
	if c == nil {
		return
	}
	c.renderedBlocks = nil
	c.dirty = true
	c.follow = true
	c.scrollY = 0
	c.dragOffset = -1
}

// onScroll moves up for a positive delta and resumes following at the bottom.
// It reports whether the viewport or follow state changed.
func (c *chatView) onScroll(delta int) bool {
	if c == nil || delta == 0 {
		return false
	}
	if c.follow {
		// Anchor the first upward scroll to the bottom of the synced content,
		// not to an offset saved before streaming grew the live tail.
		c.buf.GotoBottom()
	}
	return c.moveScrollTo(c.buf.YOffset() - delta)
}

func (c *chatView) moveScrollTo(target int) bool {
	before, wasFollowing := c.buf.YOffset(), c.follow
	c.setScrollY(target)
	return c.scrollY != before || c.follow != wasFollowing
}

// onScrollbar uses the same geometry for pointer events as for rendering.
func (c *chatView) onScrollbar(msg scrollbarJumpMsg) bool {
	if c == nil {
		return false
	}
	if msg.action == scrollbarThumbEnd {
		c.dragOffset = -1
		return false
	}
	b, needed := c.scrollbarGeometry()
	if !needed {
		c.dragOffset = -1
		return false
	}
	switch msg.action {
	case scrollbarThumbStart:
		if msg.row < 0 || msg.row >= b.trackHeight {
			return false
		}
		c.dragOffset = -1
		switch {
		case msg.row < b.thumbTop:
			return c.onScroll(b.trackHeight)
		case msg.row >= b.thumbTop+b.thumbHeight:
			return c.onScroll(-b.trackHeight)
		default:
			c.dragOffset = msg.row - b.thumbTop
			c.dragRow = msg.row
		}
	case scrollbarThumbDrag:
		if c.dragOffset < 0 || msg.row == c.dragRow {
			return false
		}
		c.dragRow = msg.row
		travel := b.travel()
		if travel == 0 {
			// Drag outside a short track to reach the conversation endpoints.
			if msg.row < 0 {
				return c.moveScrollTo(0)
			}
			if msg.row >= b.trackHeight {
				return c.moveScrollTo(b.maxOffset)
			}
			return false
		}
		top := min(max(msg.row-c.dragOffset, 0), travel)
		// Round up to invert the floor division used to render the thumb.
		return c.moveScrollTo((top*b.maxOffset + travel - 1) / travel)
	}
	return false
}

// setScrollY clamps the target and enables follow only at the bottom.
func (c *chatView) setScrollY(target int) {
	c.buf.SetYOffset(target)
	c.scrollY = c.buf.YOffset()
	c.follow = c.buf.AtBottom()
}
