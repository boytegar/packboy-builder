// /config Appearance panel: the COLOR THEME radio group — standard + presets.
// Applied live and persisted to the user-level settings file.
//
// It is a personal preference, so — unlike Self-Learning — it has no project
// scope; selecting a row persists to the user settings file.
package input

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/boytegar/packboy-builder/internal/app/kit"
	"github.com/boytegar/packboy-builder/internal/setting"
)

// ThemeSavedMsg is emitted after the appearance panel persists a theme so
// the app can refresh its settings handle and show a confirmation. The
// theme is already applied (kit.InitTheme) and written to disk by the time
// this fires.
type ThemeSavedMsg struct {
	Theme string
}

// appearanceKind tags which setting a row applies when selected.
type appearanceKind int

const (
	kindTheme appearanceKind = iota
)

// appearanceOption is one selectable row. section heads the group it belongs
// to (printed once, above the group's first row).
type appearanceOption struct {
	section  string
	kind     appearanceKind
	label    string
	desc     string
	theme    string // kindTheme: the theme value to apply
	swatches string // optional preview color dots
}

// appearanceOptions is the full, section-ordered row list.
func appearanceOptions() []appearanceOption {
	opts := []appearanceOption{
		{section: "COLOR THEME", kind: kindTheme, label: "Dark", desc: "Default dark terminal (Tokyo Night Deep)", theme: "dark", swatches: kit.TokyoNightDeepTheme.Focus.Dark},
		{section: "COLOR THEME", kind: kindTheme, label: "Light", desc: "Default light terminal (Catppuccin Latte)", theme: "light", swatches: kit.CatppuccinLatteTheme.Focus.Light},
		{section: "COLOR THEME", kind: kindTheme, label: "Auto", desc: "Match terminal appearance automatically", theme: "auto", swatches: ""},
	}

	for _, p := range kit.Presets {
		opts = append(opts, appearanceOption{
			section:  "PRESETS",
			kind:     kindTheme,
			label:    p.Name,
			desc:     p.Description,
			theme:    p.ID,
			swatches: p.RenderSwatches(),
		})
	}
	return opts
}

type appearancePanel struct {
	settings *setting.Settings

	options      []appearanceOption
	cursor       int // hovered row in options
	scrollOffset int

	// themeBaseline is the value persisted on disk, marked "● current" in the
	// group. The group is "dirty" while the cursor hovers a row that diverges
	// from it.
	themeBaseline string

	// saveErr holds the last failed persist so Render can surface it inline
	// instead of silently swallowing it. Cleared on navigation / re-entry.
	saveErr error
}

func newAppearancePanel(settings *setting.Settings) *appearancePanel {
	return &appearancePanel{settings: settings}
}

func (p *appearancePanel) Title() string { return "appearance" }

func (p *appearancePanel) Enter() {
	p.options = appearanceOptions()
	p.themeBaseline = "auto"
	if p.settings != nil {
		if data := p.settings.Snapshot(); data != nil {
			if data.Theme != "" {
				p.themeBaseline = data.Theme
			}
		}
	}
	p.cursor = indexOfTheme(p.themeBaseline)
	p.scrollOffset = 0
	p.saveErr = nil
}

// Dirty reports whether the hovered row diverges from its group's saved
// value, so the shell pins the "● unsaved" indicator.
func (p *appearancePanel) Dirty() bool {
	return !p.isCurrent(p.options[p.cursor])
}

func (p *appearancePanel) HandleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
			if p.cursor < p.scrollOffset {
				p.scrollOffset = p.cursor
			}
			// Live preview hovered theme
			kit.InitTheme(p.options[p.cursor].theme)
		}
		p.saveErr = nil
	case "down", "j":
		if p.cursor < len(p.options)-1 {
			p.cursor++
			maxVis := 10
			if p.cursor >= p.scrollOffset+maxVis {
				p.scrollOffset = p.cursor - maxVis + 1
			}
			// Live preview hovered theme
			kit.InitTheme(p.options[p.cursor].theme)
		}
		p.saveErr = nil
	case "enter", " ":
		return p.apply(p.options[p.cursor])
	}
	return nil, false
}

// apply persists (and, for the theme, live-applies) the hovered option,
// advances that group's baseline, and returns the confirmation command.
// On failure it sets saveErr, keeps the popup open (done=false), and leaves
// the baseline untouched.
func (p *appearancePanel) apply(opt appearanceOption) (tea.Cmd, bool) {
	switch opt.kind {
	case kindTheme:
		// Apply live so the switch is visible immediately.
		kit.InitTheme(opt.theme)
		if err := setting.SaveTheme(opt.theme); err != nil {
			// Keep the on-screen theme in sync with what's actually persisted:
			// revert the live apply and surface the error instead of leaving
			// the UI showing a theme that won't survive a restart.
			kit.InitTheme(p.themeBaseline)
			p.saveErr = err
			return nil, false
		}
		p.themeBaseline = opt.theme
		return func() tea.Msg { return ThemeSavedMsg{Theme: opt.theme} }, true
	}
	return nil, false
}

func (p *appearancePanel) HintLine() string {
	return keycap("↑↓") + " navigate  " + keycap("enter") + " apply"
}

func (p *appearancePanel) Render(width, _ int) string {
	var b strings.Builder

	maxVis := 10
	start := p.scrollOffset
	end := start + maxVis
	if end > len(p.options) {
		end = len(p.options)
	}

	if start > 0 {
		b.WriteString(appearanceDescStyle().Render("  ▲ more above") + "\n")
	}

	prevSection := ""
	for i := start; i < end; i++ {
		opt := p.options[i]
		if opt.section != prevSection {
			if prevSection != "" || start > 0 {
				b.WriteString("\n")
			}
			b.WriteString(renderAppearanceSection(opt.section, width))
			b.WriteString("\n\n")
			prevSection = opt.section
		}
		b.WriteString(p.renderOption(i, opt))
		b.WriteString("\n")
	}

	if end < len(p.options) {
		b.WriteString(appearanceDescStyle().Render("  ▼ more below") + "\n")
	}

	if p.saveErr != nil {
		b.WriteString("\n")
		b.WriteString(appearanceErrorStyle().Render("⚠ couldn't save: " + p.saveErr.Error()))
		b.WriteString("\n")
	}
	return b.String()
}

// renderAppearanceSection renders a section heading followed by a rule that
// fills the remaining width.
func renderAppearanceSection(title string, width int) string {
	ruleLen := max(width-lipgloss.Width(title)-1, 1)
	return appearanceSectionStyle().Render(title) + " " + appearanceRuleStyle().Render(strings.Repeat("─", ruleLen))
}

func (p *appearancePanel) renderOption(i int, opt appearanceOption) string {
	caret := "  "
	label := appearanceLabelStyle().Render(opt.label)
	if i == p.cursor {
		caret = appearanceCursorStyle().Render("▸ ")
		label = appearanceCursorStyle().Render(opt.label)
	}

	radio := appearanceRadioOffStyle().Render("○")
	current := ""
	if p.isCurrent(opt) {
		radio = appearanceRadioOnStyle().Render("●")
		current = "  " + appearanceCurrentStyle().Render("current")
	}

	// Pad labels to a common column so the descriptions line up.
	labelWidth := lipgloss.Width(opt.label)
	pad := max(20-labelWidth, 2)
	labelCell := label + strings.Repeat(" ", pad)

	swatches := ""
	if opt.swatches != "" {
		swatches = opt.swatches + " "
	}

	return caret + radio + " " + labelCell + swatches + appearanceDescStyle().Render(opt.desc) + current
}

// isCurrent reports whether opt matches the persisted theme value.
func (p *appearancePanel) isCurrent(opt appearanceOption) bool {
	return opt.theme == p.themeBaseline
}

// indexOfTheme returns the row index of the given theme value, or 0 (the
// first row) when it is unknown / unset.
func indexOfTheme(value string) int {
	for i, opt := range appearanceOptions() {
		if opt.kind == kindTheme && opt.theme == value {
			return i
		}
	}
	return 0
}

func appearanceSectionStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Primary).Bold(true)
}

func appearanceRuleStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Separator)
}

func appearanceCursorStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Focus).Bold(true)
}

func appearanceLabelStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Text)
}

func appearanceDescStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.TextDim)
}

func appearanceCurrentStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Success)
}

func appearanceRadioOnStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Success)
}

func appearanceRadioOffStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.TextDisabled)
}

func appearanceErrorStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(kit.CurrentTheme.Error)
}
