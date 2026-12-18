package conv

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/boytegar/packboy-builder/internal/setting"
)

func TestStatusClusterModelSpeed(t *testing.T) {
	p := OperationModeParams{ModelName: "deepseek", ModelSpeed: 75, WriteModelName: "deepseek", Width: 40}
	if got := renderStatusCluster(p); !strings.Contains(got, "deepseek (75tok/s)") || strings.Contains(got, "✎") {
		t.Fatalf("status = %q, want one model with speed", got)
	}
	p.Width = len(p.ModelName)
	if got := renderStatusCluster(p); !strings.Contains(got, "deepseek") || strings.Contains(got, "tok/s") {
		t.Fatalf("narrow status = %q, want model without speed", got)
	}
}

func TestClassifyContextTier_Boundaries(t *testing.T) {
	cases := []struct {
		pct  float64
		want contextTier
	}{
		{0, tierGood},     // empty context
		{49, tierGood},    // just under warn
		{50, tierGood},    // PRD §7.2: 50 stays good
		{50.01, tierWarn}, // just past good
		{51, tierWarn},
		{79, tierWarn},
		{80, tierWarn}, // PRD §7.2 off-by-one: 80 stays warn
		{81, tierBad},  // only >80 is bad
		{89, tierBad},
		{90, tierBad},
		{94, tierBad},
		{94.99, tierBad},
		{95, tierCritical}, // critical == the auto-compact trigger
		{100, tierCritical},
		{120, tierCritical}, // clamp handled upstream; classifier still critical
	}
	for _, c := range cases {
		got := classifyContextTier(c.pct)
		if got != c.want {
			t.Errorf("classifyContextTier(%.2f) = %v, want %v", c.pct, got, c.want)
		}
	}
}

func TestRenderContextBar_FillLevels(t *testing.T) {
	cases := []struct {
		name     string
		used     int
		limit    int
		wantFill int // expected number of '█' characters
		wantPct  string
	}{
		{"empty", 0, 200000, 0, "0%"},
		{"half", 100000, 200000, 5, "50%"},
		{"near-full", 190000, 200000, 10, "95%"}, // 95% rounds to 10 cells (9.5 → 10)
		{"full", 200000, 200000, 10, "100%"},
		{"oversend-clamped", 240000, 200000, 10, "100%"}, // pct > 100 clamped
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderContextBar(c.used, c.limit)
			if strings.Count(got, "█") != c.wantFill {
				t.Errorf("fill cells = %d, want %d (rendered: %q)", strings.Count(got, "█"), c.wantFill, got)
			}
			if !strings.Contains(got, c.wantPct) {
				t.Errorf("pct label %q missing from %q", c.wantPct, got)
			}
		})
	}
}

func TestRenderContextBar_NoLimit(t *testing.T) {
	got := RenderContextBar(100, 0)
	if !strings.Contains(got, "--") {
		t.Errorf("missing '--' label for unknown limit; got %q", got)
	}
	// No fill cells when denominator is unknown.
	if strings.Contains(got, "█") {
		t.Errorf("should not render fill cells for unknown limit; got %q", got)
	}
}

func TestRenderContextBar_NoNegativePercent(t *testing.T) {
	// Defensive: callers should pass non-negative, but the renderer
	// must never emit a negative percentage.
	got := RenderContextBar(-1, 200000)
	if strings.Contains(got, "-") {
		t.Errorf("negative percent rendered: %q", got)
	}
}

// TestRenderContextBar_FrameFacesOutward pins the frame glyph direction and
// weight. The arms are half blocks, not one-eighth blocks: the leading ▌ inks
// its left half and the trailing ▐ its right half, so the arm reads as part of
// the bar instead of leaving a 7/8-cell gap before the first fill cell. Swapping
// the arms puts that gap on the left and the bar looks indented next to the
// rows above it.
func TestRenderContextBar_FrameFacesOutward(t *testing.T) {
	got := stripANSI(RenderContextBar(71, 100))
	runes := []rune(got)
	if len(runes) == 0 {
		t.Fatal("empty bar")
	}
	if runes[0] != '▌' {
		t.Errorf("leading frame = %q (U+%04X), want ▌ (U+258C, ink on the left)", runes[0], runes[0])
	}
	// The frame body runs from the leading arm to the space before the percent.
	body := strings.Fields(got)[0] // "▌███░░░▐"
	frame := []rune(body)
	if last := frame[len(frame)-1]; last != '▐' {
		t.Errorf("trailing frame = %q (U+%04X), want ▐ (U+2590, ink on the right)", last, last)
	}
}

func TestRenderContextLabel(t *testing.T) {
	cases := []struct {
		name  string
		used  int
		limit int
		want  string
	}{
		{"compact", 142_000, 200_000, "ctx 142.0k/200.0k"},
		{"millions", 1_500_000, 2_000_000, "ctx 1.5M/2.0M"},
		{"unknown-limit", 5000, 0, "ctx 5.0k/--"}, // used shown, limit unknown
		{"zero-used", 0, 200_000, "ctx 0/200.0k"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderContextLabel(c.used, c.limit)
			visible := stripANSI(got)
			if visible != c.want {
				t.Errorf("RenderContextLabel(%d, %d) visible = %q, want %q (raw: %q)", c.used, c.limit, visible, c.want, got)
			}
		})
	}
}

func TestRenderContextLabelStaysCompact(t *testing.T) {
	visible := stripANSI(RenderModeStatus(OperationModeParams{
		ModelName:   "gpt-test",
		InputTokens: 0,
		InputLimit:  272_000,
		Width:       120,
	}))
	if !strings.Contains(visible, "ctx 0/272.0k") {
		t.Fatalf("RenderModeStatus() = %q, want compact ctx label", visible)
	}
	if strings.Contains(visible, "ctx       0/272.0k") {
		t.Fatalf("RenderModeStatus() = %q, ctx label must not pad the usage value", visible)
	}
}

func TestRenderCompressionsBadge(t *testing.T) {
	cases := []struct {
		name    string
		n       int
		visible string // empty means badge should not render
	}{
		{"zero-hidden", 0, ""},
		{"one", 1, "compacted ×1"},
		{"four-dim", 4, "compacted ×4"},
		{"five-warn", 5, "compacted ×5"},
		{"nine-warn", 9, "compacted ×9"},
		{"ten-error", 10, "compacted ×10"},
		{"twenty-error", 20, "compacted ×20"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderCompressionsBadge(c.n)
			visible := stripANSI(got)
			if c.visible == "" {
				if got != "" {
					t.Errorf("RenderCompressionsBadge(%d) = %q, want empty", c.n, got)
				}
				return
			}
			if visible != c.visible {
				t.Errorf("RenderCompressionsBadge(%d) visible = %q, want %q", c.n, visible, c.visible)
			}
		})
	}
}

func TestFitStatusSegments_DropsInPriorityOrder(t *testing.T) {
	// Priorities: 1=highest (drops last), 4=lowest (drops first).
	segments := []statusSegment{
		{text: "▌bar▐ 71%", priority: 1},
		{text: "ctx 142K/200K", priority: 2},
		{text: "compacted ×2", priority: 3},
		{text: "$0.04", priority: 4},
	}

	// Wide: everything fits, in original order.
	got := fitStatusSegments(segments, 100, 3)
	if len(got) != len(segments) {
		t.Fatalf("wide: kept %d segments, want %d (%q)", len(got), len(segments), got)
	}
	for i, seg := range segments {
		if got[i] != seg.text {
			t.Errorf("wide: position %d = %q, want %q", i, got[i], seg.text)
		}
	}

	// Narrow (~30 cols): lowest-priority segments drop first.
	got = fitStatusSegments(segments, 30, 3)
	joined := strings.Join(got, " · ")
	if !strings.Contains(joined, "▌bar▐ 71%") {
		t.Errorf("priority-1 segment should survive at width 30; got %q", joined)
	}
	if strings.Contains(joined, "$0.04") {
		t.Errorf("priority-4 (cost) should drop first at width 30; got %q", joined)
	}
}

func TestFitStatusSegments_NeverTruncatesMidSegment(t *testing.T) {
	segments := []statusSegment{{text: "exactly12ch", priority: 1}}

	// Just enough room (segment is 11 cols wide).
	if got := fitStatusSegments(segments, 11, 3); len(got) != 1 || got[0] != "exactly12ch" {
		t.Errorf("segment should fit at width=its own width; got %q", got)
	}
	// One col too narrow: drop the whole segment, never truncate.
	if got := fitStatusSegments(segments, 10, 3); len(got) != 0 {
		t.Errorf("segment must drop, not truncate, when it doesn't fit; got %q", got)
	}
}

func TestFitStatusSegments_PreservesOriginalOrder(t *testing.T) {
	// Survivors keep their caller-supplied order even though the highest
	// priority (dropped last) is the second segment.
	segments := []statusSegment{
		{text: "first", priority: 2},
		{text: "second", priority: 1},
	}
	got := fitStatusSegments(segments, 100, 3)
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("survivors should keep original order; got %q", got)
	}
}

func TestFitStatusSegments_AccountsForSeparatorWidth(t *testing.T) {
	// Two 5-col segments need 5 + sepWidth + 5 columns together. With a
	// 3-col separator that's 13; one column short drops the lower-priority
	// (higher-number) second segment.
	segments := []statusSegment{
		{text: "aaaaa", priority: 1},
		{text: "bbbbb", priority: 2},
	}
	if got := fitStatusSegments(segments, 13, 3); len(got) != 2 {
		t.Errorf("both should fit at width 13 (5+3+5); got %q", got)
	}
	if got := fitStatusSegments(segments, 12, 3); len(got) != 1 || got[0] != "aaaaa" {
		t.Errorf("separator should push the second segment out at width 12; got %q", got)
	}
}

// TestRenderModeStatus_ContextRendersBelowEffort pins the relocated layout:
// the model occupies the primary row, effort sits on its own row, and the bar
// + ctx label render on the row directly beneath effort — never on the model
// row. Regression guard for the ctx-under-effort move.
func TestRenderModeStatus_ContextRendersBelowEffort(t *testing.T) {
	out := stripANSI(RenderModeStatus(OperationModeParams{
		ModelName:      "gpt-test-long-name",
		InputTokens:    142_000,
		InputLimit:     200_000,
		ThinkingEffort: "high",
		Width:          120,
	}))
	lines := strings.Split(out, "\n")
	if len(lines) < 3 {
		t.Fatalf("want model row + effort row + ctx row; got %d lines: %q", len(lines), out)
	}
	if !strings.Contains(lines[0], "gpt-test-long-name") {
		t.Errorf("line 1 must carry the model name; got %q", lines[0])
	}
	if strings.Contains(lines[0], "ctx") {
		t.Errorf("ctx must not sit on the model row; got %q", lines[0])
	}
	if !strings.Contains(lines[1], "effort: high") {
		t.Errorf("line 2 must carry the effort badge; got %q", lines[1])
	}
	if !strings.Contains(lines[2], "ctx 142.0k/200.0k") {
		t.Errorf("ctx label must render below effort; got %q", lines[2])
	}
	// The bar now leads the row: "▌███░░░░░░░▐ 71% · ctx 142.0k/200.0k".
	barIdx := strings.Index(lines[2], "▐ 71%")
	labelIdx := strings.Index(lines[2], "ctx 142.0k/200.0k")
	if barIdx < 0 {
		t.Fatalf("context bar must render on the ctx row; got %q", lines[2])
	}
	if labelIdx < barIdx {
		t.Errorf("bar must sit left of the ctx label; got %q", lines[2])
	}
}

// TestRenderModeStatus_RowsShareGutter pins the uniform left gutter: the mode
// row, the effort row, and the ctx (usage bar) row all start at the same
// column, so the block reads as one aligned stack rather than a ragged edge.
func TestRenderModeStatus_RowsShareGutter(t *testing.T) {
	out := stripANSI(RenderModeStatus(OperationModeParams{
		ModelName:      "gpt-test-long-name",
		InputTokens:    142_000,
		InputLimit:     200_000,
		ThinkingEffort: "high",
		Width:          120,
	}))
	lines := strings.Split(out, "\n")
	if len(lines) < 3 {
		t.Fatalf("want model row + effort row + ctx row; got %d lines: %q", len(lines), out)
	}
	gutter := len(lines[1]) - len(strings.TrimLeft(lines[1], " "))
	if gutter == 0 {
		t.Fatalf("effort row must carry the gutter; got %q", lines[1])
	}
	if got := len(lines[0]) - len(strings.TrimLeft(lines[0], " ")); got != gutter {
		t.Errorf("mode row gutter = %d, want %d (must match effort); got %q", got, gutter, lines[0])
	}
	if got := len(lines[2]) - len(strings.TrimLeft(lines[2], " ")); got != gutter {
		t.Errorf("ctx row gutter = %d, want %d (must match effort); got %q", got, gutter, lines[2])
	}
	if !strings.HasPrefix(strings.TrimLeft(lines[2], " "), "▌") {
		t.Errorf("ctx row must lead with the bar frame; got %q", lines[2])
	}
}

func TestRenderStatusCluster_TokenUsageIsSticky(t *testing.T) {
	// Context usage must survive at every narrow width — it owns its own row,
	// so the model name can never push the ctx label off screen. The bar is the
	// first thing to go, so it is not asserted at these widths.
	cases := []struct {
		name  string
		width int
	}{
		{"narrow-40", 40},
		{"narrow-30", 30},
		{"narrow-25", 25},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := stripANSI(RenderModeStatus(OperationModeParams{
				ModelName:   "gpt-test-long-name",
				InputTokens: 142_000,
				InputLimit:  200_000,
				Width:       c.width,
			}))
			// ctx label must survive at all narrow widths — it is the sticky token-usage signal
			if !strings.Contains(out, "ctx") {
				t.Errorf("ctx label must be sticky at width %d; got %q", c.width, out)
			}
			// the model name must drop before the token usage does
			if strings.Contains(out, "gpt-test-long-name") {
				t.Errorf("model name should drop at width %d to keep token usage visible; got %q", c.width, out)
			}
		})
	}
}

// At a medium-narrow width the context bar should still render alongside the ctx label.
// The model name may also fit at this width — the guarantee under test is that the bar
// is not prematurely dropped while room remains.
func TestRenderStatusCluster_ContextBarSurvivesAtMediumWidth(t *testing.T) {
	out := stripANSI(RenderModeStatus(OperationModeParams{
		ModelName:   "gpt-test-long-name",
		InputTokens: 142_000,
		InputLimit:  200_000,
		Width:       70,
	}))
	if !strings.Contains(out, "ctx") {
		t.Errorf("ctx label must survive at width 70; got %q", out)
	}
	if !strings.Contains(out, "▌") {
		t.Errorf("context bar must survive at width 70; got %q", out)
	}
}

// TestRenderContextLine_BarFlexesToWidth pins the match-parent contract: the
// bar body grows with the terminal and never covers the numeric label or the
// auto-compact hint. Regression guard for the fixed-10-cell bar.
func TestRenderContextLine_BarFlexesToWidth(t *testing.T) {
	barCells := func(width int) int {
		out := stripANSI(RenderModeStatus(OperationModeParams{
			ModelName:   "m",
			InputTokens: 142_000,
			InputLimit:  200_000,
			Width:       width,
		}))
		for _, ln := range strings.Split(out, "\n") {
			if !strings.Contains(ln, "ctx") {
				continue
			}
			start := strings.Index(ln, "▌")
			end := strings.Index(ln, "▐")
			if start < 0 || end <= start {
				return 0 // bar dropped at this width
			}
			return len([]rune(ln[start+1 : end]))
		}
		return -1
	}

	narrow, wide := barCells(60), barCells(120)
	if narrow <= 0 || wide <= 0 {
		t.Fatalf("bar must render at 60 and 120; got narrow=%d wide=%d", narrow, wide)
	}
	if wide <= narrow {
		t.Errorf("bar must flex with width: 120 col bar = %d cells, want > 60 col bar = %d", wide, narrow)
	}
}

// TestRenderContextLine_NeverCoversLabel asserts the bar reserves room for the
// numeric ctx label and the hint at every width: the row fits the terminal and
// the label is always present and intact.
func TestRenderContextLine_NeverCoversLabel(t *testing.T) {
	for width := 24; width <= 160; width++ {
		out := stripANSI(RenderModeStatus(OperationModeParams{
			ModelName:   "m",
			InputTokens: 190_000, // near-critical, so the hint also renders
			InputLimit:  200_000,
			Width:       width,
		}))
		for _, ln := range strings.Split(out, "\n") {
			if !strings.Contains(ln, "ctx") {
				continue
			}
			if w := lipgloss.Width(ln); w > width {
				t.Errorf("width %d: ctx row overruns terminal (%d cols): %q", width, w, ln)
			}
			if !strings.Contains(ln, "ctx 190.0k/200.0k") {
				t.Errorf("width %d: ctx label must stay intact; got %q", width, ln)
			}
		}
	}
}

func TestRenderOperationModeIndicator_AutoPilotCounts(t *testing.T) {
	cases := []struct {
		name        string
		approvals   int
		escalations int
		wantApprove bool
		wantEscal   bool
	}{
		{"fresh session hides both", 0, 0, false, false},
		{"approvals only", 3, 0, true, false},
		{"escalations only", 0, 2, false, true},
		{"both", 3, 2, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := stripANSI(RenderOperationModeIndicator(setting.ModeAutoPilot, c.approvals, c.escalations, false))
			if !strings.Contains(out, "autopilot on") {
				t.Fatalf("missing base label: %q", out)
			}
			if got := strings.Contains(out, "approved"); got != c.wantApprove {
				t.Errorf("approved shown=%v, want %v (out=%q)", got, c.wantApprove, out)
			}
			if got := strings.Contains(out, "escalated"); got != c.wantEscal {
				t.Errorf("escalated shown=%v, want %v (out=%q)", got, c.wantEscal, out)
			}
		})
	}
}

func TestRenderOperationModeIndicator_CountsOnlyInAutoPilot(t *testing.T) {
	// Approvals/escalations are an auto-review concept; other modes never show them.
	out := stripANSI(RenderOperationModeIndicator(setting.ModeAutoAccept, 5, 4, false))
	if strings.Contains(out, "approved") || strings.Contains(out, "escalated") {
		t.Errorf("accept-edits mode must not show review counts: %q", out)
	}
}

func TestRenderOperationModeIndicator_Thinking(t *testing.T) {
	// While the copilot decides, the indicator shows "thinking…" and drops the
	// "on"/counts so the transient state lives here, not in a transcript line.
	out := stripANSI(RenderOperationModeIndicator(setting.ModeAutoPilot, 3, 1, true))
	if !strings.Contains(out, "thinking…") {
		t.Fatalf("missing thinking label: %q", out)
	}
	if strings.Contains(out, "approved") || strings.Contains(out, "escalated") {
		t.Errorf("thinking must suppress the counts: %q", out)
	}
}
