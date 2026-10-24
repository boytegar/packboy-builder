package kit

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type themeSelectedMsg struct {
	Theme string
}

func themeTitleStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).MarginBottom(1).Foreground(CurrentTheme.TextBright)
}

func themeActiveStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(CurrentTheme.Focus)
}

func themeItemStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(CurrentTheme.Text)
}

func themeDescStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(CurrentTheme.TextDim)
}

func themeHintStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(CurrentTheme.TextDim).MarginTop(1)
}

type themeChoiceItem struct {
	label    string
	value    string
	desc     string
	swatches string
}

func buildThemeChoices() []themeChoiceItem {
	var choices []themeChoiceItem
	for _, p := range Presets {
		choices = append(choices, themeChoiceItem{
			label:    p.Name,
			value:    p.ID,
			desc:     p.Description,
			swatches: p.RenderSwatches(),
		})
	}
	choices = append(choices, themeChoiceItem{
		label:    "Auto",
		value:    "auto",
		desc:     "Match terminal appearance automatically",
		swatches: "○ ○ ○",
	})
	return choices
}

var themeChoices = buildThemeChoices()

type themeSelectorModel struct {
	cursor       int
	scrollOffset int
	maxVisible   int
	choices      []themeChoiceItem
}

func newThemeSelector() themeSelectorModel {
	choices := buildThemeChoices()
	return themeSelectorModel{
		cursor:       0,
		scrollOffset: 0,
		maxVisible:   10,
		choices:      choices,
	}
}

func (m themeSelectorModel) Init() tea.Cmd {
	// Live preview initial selection
	if len(m.choices) > 0 {
		InitTheme(m.choices[m.cursor].value)
	}
	return nil
}

func (m themeSelectorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch key.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			if m.cursor < m.scrollOffset {
				m.scrollOffset = m.cursor
			}
			InitTheme(m.choices[m.cursor].value)
		}
	case "down", "j":
		if m.cursor < len(m.choices)-1 {
			m.cursor++
			if m.cursor >= m.scrollOffset+m.maxVisible {
				m.scrollOffset = m.cursor - m.maxVisible + 1
			}
			InitTheme(m.choices[m.cursor].value)
		}
	case "enter", "space":
		return m, func() tea.Msg { return themeSelectedMsg{Theme: m.choices[m.cursor].value} }
	case "ctrl+c", "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m themeSelectorModel) View() tea.View {
	var s strings.Builder
	fmt.Fprintf(&s, "%s\n\n", themeTitleStyle().Render("Choose a Color Theme ("+fmt.Sprintf("%d choices", len(m.choices))+")"))

	start := m.scrollOffset
	end := start + m.maxVisible
	if end > len(m.choices) {
		end = len(m.choices)
	}

	if start > 0 {
		fmt.Fprintf(&s, "  %s\n", themeDescStyle().Render("▲ more above"))
	}

	for i := start; i < end; i++ {
		opt := m.choices[i]
		cursor := "  "
		style := themeItemStyle()
		if i == m.cursor {
			cursor = "▶ "
			style = themeActiveStyle()
		}

		// Padded label
		label := style.Render(opt.label)
		labelWidth := lipgloss.Width(opt.label)
		pad := max(22-labelWidth, 2)
		spacer := strings.Repeat(" ", pad)

		fmt.Fprintf(&s, "%s%s%s%s  %s\n", cursor, label, spacer, opt.swatches, themeDescStyle().Render(opt.desc))
	}

	if end < len(m.choices) {
		fmt.Fprintf(&s, "  %s\n", themeDescStyle().Render("▼ more below"))
	}

	s.WriteString(themeHintStyle().Render("\n↑/↓ or j/k to navigate · enter to confirm · q to quit"))
	return tea.NewView(s.String())
}

type themeCapture struct {
	inner    themeSelectorModel
	selected string
}

func (c themeCapture) Init() tea.Cmd { return c.inner.Init() }

func (c themeCapture) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if sel, ok := msg.(themeSelectedMsg); ok {
		c.selected = sel.Theme
		return c, tea.Quit
	}
	inner, cmd := c.inner.Update(msg)
	c.inner = inner.(themeSelectorModel)
	return c, cmd
}

func (c themeCapture) View() tea.View { return c.inner.View() }

// RunThemeSelector opens the theme selector and returns the chosen theme.
// Returns an empty string if the user quit without selecting.
func RunThemeSelector() (string, error) {
	p := tea.NewProgram(themeCapture{inner: newThemeSelector()})
	final, err := p.Run()
	if err != nil {
		return "", err
	}
	if fc, ok := final.(themeCapture); ok {
		return fc.selected, nil
	}
	return "", nil
}
