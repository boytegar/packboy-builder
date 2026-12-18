// Package conv: status-bar components — context bar, color tiers,
// compressions badge, and the responsive segment allocator. Pure
// functions over primitives; the orchestrator (RenderModeStatus) wires
// them to env state.
package conv

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/boytegar/packboy-builder/internal/app/kit"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/setting"
)

// Threshold percentages for the 4 PRD §7.2 color tiers.
const (
	pctGood     = 50.0
	pctWarn     = 80.0
	pctCritical = autoCompactThreshold // critical tier == auto-compact trigger

	// contextBarWidth is the fallback cell count for the visual bar (PRD §7.1).
	// It applies only when no terminal width is known; with a width the bar
	// flexes to fill the row (see contextBarMinCells).
	contextBarWidth = 10

	// contextBarMinCells is the narrowest bar body worth drawing. Below this
	// the bar is dropped whole rather than rendered as a one-cell sliver —
	// the numeric label still renders, so the budget never goes unreadable.
	contextBarMinCells = 4

	// contextBarFrameCols is the fixed overhead of the bar's own frame: the
	// two half-block glyphs (▌ ▐) bracketing the cells.
	contextBarFrameCols = 2

	// contextRowIndent is the gutter RenderModeStatus prepends to the context
	// row so it lines up with the mode and effort rows above it — the whole
	// status block then shares one left edge. The flex budget subtracts it.
	contextRowIndent = 2
)

// contextTier classifies a context-window fill percentage into one of
// the 4 PRD §7.2 tiers. Off-by-one preserved: 80 itself falls into warn,
// only strictly-greater-than-80 is bad. ≥95 is critical.
type contextTier int

const (
	tierNone     contextTier = iota // pct unknown — denominator missing
	tierGood                        // [0, 50]    healthy
	tierWarn                        // (50, 80]   watch
	tierBad                         // (80, 95)   pressure
	tierCritical                    // [95, 100+] imminent compression
)

// classifyContextTier maps a percentage to its tier. Defensive for
// out-of-range inputs: pct < 0 returns tierGood, pct > 100 returns
// tierCritical. Renderers should still clamp for clean display.
func classifyContextTier(pct float64) contextTier {
	switch {
	case pct <= pctGood: // pct ≤ 50
		return tierGood
	case pct <= pctWarn: // 50 < pct ≤ 80
		return tierWarn
	case pct < pctCritical: // 80 < pct < 95
		return tierBad
	default: // pct ≥ 95
		return tierCritical
	}
}

// style resolves a tier to a lipgloss style composed from existing
// theme tokens (per project decision: no new theme infrastructure).
func (t contextTier) style() lipgloss.Style {
	switch t {
	case tierGood:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Success)
	case tierWarn:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Warning)
	case tierBad:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Error)
	case tierCritical:
		// Critical = Error + Bold. Distinct from "bad" without adding a
		// new theme token.
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Error).Bold(true)
	default: // tierNone
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	}
}

// RenderContextBar renders the bar with the default 10-cell body, used when
// the caller has no terminal width to flex against:
//
//	"▌██████░░░░▐ 71%"   normal case
//	"▌----------▐ --"    when limit is 0 (unknown)
//
// The frame uses half-block glyphs (▌/▐) instead of brackets so the bar
// body and the frame share the same cell height; bracket arms like [] are
// taller than the bar fill, causing a visual mis-match. The arms face outward
// — leading ▌ inks its left half, trailing ▐ its right half — so each arm
// shares its cell with the bar rather than leaving a 7/8-cell gap before the
// first fill cell.
func RenderContextBar(used, limit int) string {
	return renderContextBar(used, limit, contextBarWidth)
}

// renderContextBar draws the bar with `cells` fill columns. Extracted from the
// public RenderContextBar so the status row can pass a flexed cell count.
func renderContextBar(used, limit, cells int) string {
	if cells < 1 {
		cells = 1
	}
	if limit <= 0 {
		dim := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
		return dim.Render("▌" + strings.Repeat("-", cells) + "▐ --")
	}
	if used < 0 {
		used = 0
	}
	pct := float64(used) / float64(limit) * 100
	if pct > 100 {
		pct = 100
	}
	filled := int((pct/100)*float64(cells) + 0.5) // round to nearest cell
	if filled > cells {
		filled = cells
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("░", cells-filled)
	style := classifyContextTier(pct).style()
	return style.Render(fmt.Sprintf("▌%s▐ %d%%", bar, int(pct+0.5)))
}

// contextLabel renders the muted "ctx used/limit" segment. An empty limitText
// renders the limit as "--" (unknown).
func contextLabel(usedText, limitText string) string {
	muted := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	if limitText == "" {
		return muted.Render(fmt.Sprintf("ctx %s/--", usedText))
	}
	return muted.Render(fmt.Sprintf("ctx %s/%s", usedText, limitText))
}

// RenderContextLabel renders the "ctx X/Y" segment using compact
// humanized numbers (PRD §7.4). Limit renders as "--" when unknown.
func RenderContextLabel(used, limit int) string {
	if limit <= 0 {
		return contextLabel(kit.FormatTokenCount(used), "")
	}
	return contextLabel(kit.FormatTokenCount(used), kit.FormatTokenCount(limit))
}

// compressionBadgeStyle escalates color with count (PRD §7.5):
//
//	<5     muted
//	5–9    warn
//	≥10    error
func compressionBadgeStyle(n int) lipgloss.Style {
	switch {
	case n >= 10:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Error)
	case n >= 5:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Warning)
	default:
		return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	}
}

// RenderCompressionsBadge returns the "compacted ×N" badge or "" when n ≤ 0.
// Plain text (no emoji) keeps the status line aligned across terminals; color
// escalates with the count per compressionBadgeStyle.
func RenderCompressionsBadge(n int) string {
	if n <= 0 {
		return ""
	}
	return compressionBadgeStyle(n).Render(fmt.Sprintf("compacted ×%d", n))
}

// statusSegment is one keep-or-drop unit of the status line's right cluster.
// Under width pressure whole segments are dropped, never truncated mid-text.
type statusSegment struct {
	text     string // already-rendered (styled) text
	priority int    // 1 = most important (dropped last); larger drops first
}

// fitStatusSegments returns the segments that fit within maxWidth when joined
// by a separator of sepWidth visible columns, preserving their caller-supplied
// order. Under width pressure it drops the highest-priority-number segments
// first; survivors keep the original order so the layout still reads naturally.
func fitStatusSegments(segments []statusSegment, maxWidth, sepWidth int) []string {
	if maxWidth <= 0 || len(segments) == 0 {
		return nil
	}

	// Decide keep/drop in priority order (most important first) without
	// disturbing the original order the survivors are emitted in.
	byPriority := make([]int, len(segments))
	for i := range byPriority {
		byPriority[i] = i
	}
	sort.SliceStable(byPriority, func(a, b int) bool {
		return segments[byPriority[a]].priority < segments[byPriority[b]].priority
	})

	keep := make([]bool, len(segments))
	remaining := maxWidth
	kept := 0
	for _, i := range byPriority {
		need := lipgloss.Width(segments[i].text)
		if kept > 0 {
			need += sepWidth // every segment after the first costs a separator
		}
		if need > remaining {
			continue
		}
		keep[i] = true
		remaining -= need
		kept++
	}

	out := make([]string, 0, kept)
	for i, seg := range segments {
		if keep[i] {
			out = append(out, seg.text)
		}
	}
	return out
}

// OperationModeParams holds the parameters needed for rendering mode status.
type OperationModeParams struct {
	Mode              setting.OperationMode
	Bypass            bool   // orthogonal /yolo flag — rendered as a separate badge
	Persona           string // active persona name ("" = built-in default)
	InputTokens       int
	InputLimit        int
	ModelName         string
	ModelSpeed        float64 // latest output tokens/sec; zero means unavailable
	WriteModelName    string  // default model for write-enabled subagents (swarm); shown when set and distinct from ModelName
	StatusMessage     string
	ConversationCost  llm.CostTotal
	Compressions      int // session compact count, drives the "compacted ×N" badge
	Width             int
	ThinkingEffort    string
	ReviewApprovals   int  // auto-review approvals this session, shown next to the mode
	ReviewEscalations int  // auto-review escalations to the user this session
	AutopilotThinking bool // the copilot is mid-decision — show "thinking…" on the mode indicator
	Frame             int  // monotonic animation frame counter for shimmering/pulsing status elements
}

// RenderModeStatus renders the combined mode status block.
//
// Line 1 holds the mode indicator (left) and the model cluster (right): model
// name, transient status message, compressions badge, cost. Line 2 holds the
// effort badge, the bypass indicator when /yolo is on, and the persona tag.
// Line 3 holds the context usage — the visual bar followed by the "ctx X/Y"
// label — so a long model name or a wide cost can never squeeze the context
// budget off the screen.
func RenderModeStatus(params OperationModeParams) string {
	var leftParts []string

	if modeStatus := RenderOperationModeIndicator(params.Mode, params.ReviewApprovals, params.ReviewEscalations, params.AutopilotThinking, params.Frame); modeStatus != "" {
		leftParts = append(leftParts, modeStatus)
	}

	left := strings.Join(leftParts, "  ")

	// The right cluster gets whatever the left segment leaves behind, minus the
	// inter-segment gap, so its own fit pass can drop optional pieces (cost,
	// compressions, then the model name) instead of overrunning the terminal.
	primary := left
	clusterParams := params
	if params.Width > 0 {
		clusterParams.Width = params.Width - lipgloss.Width(left) - 2
	}
	if right := renderStatusCluster(clusterParams); right != "" {
		gap := 2
		if params.Width > 0 {
			gap = max(2, params.Width-lipgloss.Width(left)-lipgloss.Width(right)-1)
		}
		primary = left + strings.Repeat(" ", gap) + right
	}

	// Second line: effort badge on the left, bypass indicator to its right
	// when /yolo is on. Effort lives only here (not on the model line) so it
	// is never duplicated.
	var secondParts []string
	if effortBadge := RenderEffortBadge(params.ThinkingEffort); effortBadge != "" {
		secondParts = append(secondParts, "  "+effortBadge)
	}
	if params.Bypass {
		if bypassStatus := RenderBypassIndicator(); bypassStatus != "" {
			secondParts = append(secondParts, bypassStatus)
		}
	}
	second := ""
	if len(secondParts) > 0 {
		second = strings.Join(secondParts, " ") + RenderPersonaTag(params.Persona)
	}

	// Third line: context usage, below effort, sharing the same left gutter so
	// the mode, effort, and usage rows all start on one column.
	third := ""
	if ctxLine := renderContextLine(params); ctxLine != "" {
		third = strings.Repeat(" ", contextRowIndent) + ctxLine
	}

	lines := []string{primary}
	// Blank placeholder lines are dropped so the block never grows a gap when
	// an optional row is empty (e.g. effort "none" with no bypass).
	for _, extra := range []string{second, third} {
		if extra != "" {
			lines = append(lines, extra)
		}
	}
	return strings.Join(lines, "\n")
}

// contextBarCellsFor estimates the bar body cells that fit on the context row.
// The row carries the contextRowIndent gutter and every segment is joined by
// ` · `. `label` and `hint` are reserved first — the bar takes what is left, so
// it can never cover or crowd them out. The estimate assumes the widest percent
// text (" 100%"); the caller trims any surplus after rendering, so the row is
// exact.
func contextBarCellsFor(width int, label, hint string) int {
	if width <= 0 {
		return contextBarWidth
	}
	const (
		sepCols     = 3 // " · "
		pctTextCols = 5 // widest trailing " 100%" inside the bar segment
	)
	reserved := lipgloss.Width(label) + pctTextCols + sepCols
	if hint != "" {
		reserved += lipgloss.Width(hint) + sepCols
	}
	return width - contextRowIndent - reserved - contextBarFrameCols
}

// renderContextLine composes the context-usage row: the visual bar (left) then
// the numeric "ctx X/Y" label, followed by the auto-compact hint. The bar
// flexes to fill the leftover row width (match-parent), but the numeric label
// and its hint are reserved first — the bar can never cover them. Below
// contextBarMinCells the bar is dropped whole and the label renders alone.
func renderContextLine(p OperationModeParams) string {
	muted := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	sep := muted.Render(" · ")

	label := RenderContextLabel(p.InputTokens, p.InputLimit)
	hint := ""
	if p.InputLimit > 0 {
		hint = compactStatusHint(float64(p.InputTokens) / float64(p.InputLimit) * 100)
	}

	if p.Width <= 0 {
		out := label
		if bar := RenderContextBar(p.InputTokens, p.InputLimit); bar != "" {
			out = bar + sep + label
		}
		if hint != "" {
			out += sep + muted.Render(hint)
		}
		return out
	}

	// The row is rendered with a contextRowIndent gutter by RenderModeStatus, so
	// the fit budget is the width minus that gutter.
	budget := p.Width - contextRowIndent

	cells := contextBarCellsFor(p.Width, label, hint)
	bar := ""
	if cells >= contextBarMinCells {
		bar = renderContextBar(p.InputTokens, p.InputLimit, cells)
	}

	// The cell estimate assumes the widest percent text. Trim the surplus so the
	// row lands exactly on the budget instead of leaving a ragged gap. Bounded
	// by the estimate's slack — one or two cells in practice.
	rowWidth := func() int {
		w := lipgloss.Width(label)
		if bar != "" {
			w += lipgloss.Width(bar) + lipgloss.Width(sep)
		}
		if hint != "" {
			w += lipgloss.Width(hint) + lipgloss.Width(sep)
		}
		return w
	}
	for bar != "" && rowWidth() > budget && cells > contextBarMinCells {
		cells--
		bar = renderContextBar(p.InputTokens, p.InputLimit, cells)
	}
	if bar != "" && rowWidth() > budget {
		// Still over budget: the row cannot hold a minimum-width bar next to the
		// label. Drop the bar rather than truncate — the numbers are the point.
		bar = ""
	}

	// Segments are listed in display order (bar · label · hint); the priority
	// numbers decide drops only, so survivors keep their natural left-to-right
	// reading order. The numeric label is the whole point of this row, so it is
	// the stickiest piece and outlives the bar and the hint.
	const (
		prioContextLabel = 1 // sticky — the numbers survive any width
		prioContextBar   = 2
		prioContextHint  = 3
	)
	var segments []statusSegment
	if bar != "" {
		segments = append(segments, statusSegment{text: bar, priority: prioContextBar})
	}
	segments = append(segments, statusSegment{text: label, priority: prioContextLabel})
	if hint != "" {
		segments = append(segments, statusSegment{text: muted.Render(hint), priority: prioContextHint})
	}
	return strings.Join(fitStatusSegments(segments, budget, lipgloss.Width(sep)), sep)
}

// RenderBypassIndicator renders the orthogonal /yolo bypass badge on its own
// line below the mode indicator when /yolo is on.
func RenderBypassIndicator() string {
	style := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Error)
	hint := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted).Render(" (/yolo)")
	return "  " + style.Render("⚡ bypass on") + hint
}

// RenderPersonaTag renders the active persona name as a dim badge, used to the
// right of the bypass indicator. Empty name returns "" (hide when default).
func RenderPersonaTag(name string) string {
	if name == "" {
		return ""
	}
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted).Render("· " + name)
}

// renderStatusCluster composes the status line's right-hand cluster, in
// display order: model name, optional transient status message, the optional
// compressions badge, and the optional cost. Context usage is NOT part of this
// cluster — it renders on its own row below effort (renderContextLine), where
// it is never fighting the model name for width. Each piece is a statusSegment
// with a drop priority; fitStatusSegments drops the least important first when
// the terminal is too narrow to hold them all.
func renderStatusCluster(p OperationModeParams) string {
	if p.ModelName == "" {
		return ""
	}
	muted := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	sep := muted.Render(" · ")

	// Priority is the drop order: 1 = stickiest (drops last), larger drops first.
	// On this row the model name is the load-bearing segment, so it outranks the
	// optional badges; context usage already has its own row and never competes.
	const (
		prioModelName     = 1 // sticky: this row exists to name the model
		prioWriteModel    = 2
		prioStatusMessage = 3
		prioCompressions  = 4
		prioCost          = 5
	)

	modelLabel := p.ModelName
	if p.ModelSpeed > 0 {
		var speed string
		if p.ModelSpeed < 1 {
			speed = fmt.Sprintf("%.2g", p.ModelSpeed)
		} else {
			speed = fmt.Sprintf("%.0f", p.ModelSpeed)
		}
		label := fmt.Sprintf("%s (%stok/s)", p.ModelName, speed)
		if lipgloss.Width(label) <= p.Width {
			modelLabel = label
		}
	}
	segments := []statusSegment{
		{text: muted.Render(modelLabel), priority: prioModelName},
	}
	if p.WriteModelName != "" && p.WriteModelName != p.ModelName {
		segments = append(segments, statusSegment{
			text:     muted.Render("✎ " + p.WriteModelName),
			priority: prioWriteModel,
		})
	}
	if p.StatusMessage != "" {
		segments = append(segments, statusSegment{text: muted.Render(p.StatusMessage), priority: prioStatusMessage})
	}

	if badge := RenderCompressionsBadge(p.Compressions); badge != "" {
		segments = append(segments, statusSegment{text: badge, priority: prioCompressions})
	}
	if !p.ConversationCost.IsZero() {
		segments = append(segments, statusSegment{text: muted.Render(kit.FormatCostTotal(p.ConversationCost)), priority: prioCost})
	}

	survivors := fitStatusSegments(segments, p.Width, lipgloss.Width(sep))
	return strings.Join(survivors, sep)
}

func compactStatusHint(percent float64) string {
	switch {
	case percent >= pctCritical:
		return "auto-compact"
	case percent > pctWarn:
		return fmt.Sprintf("compact at %d%%", int(pctCritical))
	default:
		return ""
	}
}

// RenderOperationModeIndicator returns the mode status indicator for every
// operation mode — always visible so the active mode is obvious at a glance
// below the context bar.
func RenderOperationModeIndicator(mode setting.OperationMode, reviewApprovals, reviewEscalations int, autopilotThinking bool, frame ...int) string {
	var icon, label string
	var clr kit.AdaptiveColor

	switch mode {
	case setting.ModeNormal:
		icon = ""
		label = "default mode"
		clr = kit.CurrentTheme.Muted
	case setting.ModeReadOnly:
		icon = "🔒"
		label = " chat mode (read-only)"
		clr = kit.CurrentTheme.Accent
	case setting.ModeSwarm:
		icon = "🐝"
		label = " agent mode (swarm)"
		clr = kit.CurrentTheme.Accent
	case setting.ModeAutoAccept:
		icon = "⏵⏵"
		label = " accept edits on"
		clr = kit.CurrentTheme.Success
	case setting.ModeAutoPilot:
		icon = "⏵⏵"
		label = " autopilot on"
		clr = kit.CurrentTheme.Warning
	default:
		return ""
	}

	if mode == setting.ModeAutoPilot {
		if autopilotThinking {
			f := 0
			if len(frame) > 0 {
				f = frame[0]
			}
			prefix := lipgloss.NewStyle().Foreground(clr).Render(icon + " autopilot · ")
			thinking := kit.ShimmerText("thinking…", f)
			hint := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted).Render(" (shift+tab to cycle)")
			return "  " + prefix + thinking + hint
		} else {
			if reviewApprovals > 0 {
				label += fmt.Sprintf(" · %d approved", reviewApprovals)
			}
			if reviewEscalations > 0 {
				label += fmt.Sprintf(" · %d escalated", reviewEscalations)
			}
		}
	}

	style := lipgloss.NewStyle().Foreground(clr)
	hint := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted).Render(" (shift+tab to cycle)")
	return "  " + style.Render(icon+label) + hint
}

func RenderThinkingIndicator(effort string) string {
	if effort == "" || effort == "off" || effort == "none" {
		return ""
	}
	style := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted)
	hint := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Muted).Render(" (ctrl+t to cycle)")
	return "  " + style.Render("✦ "+effort) + hint
}

// RenderEffortBadge produces a compact "effort: high" label rendered above
// the text input so the active thinking level is always visible.
func RenderEffortBadge(effort string) string {
	if effort == "" {
		effort = llm.EffortNone
	}
	labelStyle := lipgloss.NewStyle().Foreground(kit.CurrentTheme.TextDim)
	valueStyle := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Focus).Bold(true)
	return labelStyle.Render("effort: ") + valueStyle.Render(effort)
}
