package app

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/boytegar/packboy-builder/internal/app/kit"
)

var (
	letterP = []string{
		"██████ ",
		"██   ██",
		"██████ ",
		"██     ",
		"██     ",
		"██     ",
	}
	letterC = []string{
		" ██████",
		"██     ",
		"██     ",
		"██     ",
		"██     ",
		" ██████",
	}
	letterB = []string{
		"██████ ",
		"██   ██",
		"██████ ",
		"██   ██",
		"██   ██",
		"██████ ",
	}
)

var letterPatterns = [][]string{letterP, letterC, letterB}

const (
	letterCols        = 7
	letterRows        = 6
	letterSpacing     = 3
	defaultTickFreq   = 35 * time.Millisecond
	splashTotalLength = 4 * time.Second
)

type splashTickMsg struct {
	time time.Time
}

type splashModel struct {
	active         bool
	width          int
	height         int
	startTime      time.Time
	now            time.Time
	letterDuration time.Duration
	tickInterval   time.Duration
	tickCount      int
}

func newSplashModel(width, height int) *splashModel {
	return &splashModel{
		active:         true,
		width:          width,
		height:         height,
		letterDuration: splashTotalLength / time.Duration(len(letterPatterns)),
		tickInterval:   defaultTickFreq,
	}
}

func (s *splashModel) IsActive() bool {
	return s != nil && s.active
}

func (s *splashModel) Resize(width, height int) {
	s.width = width
	s.height = height
}

func (s *splashModel) Init() tea.Cmd {
	s.startTime = time.Now()
	s.now = s.startTime
	return tea.Tick(s.tickInterval, func(t time.Time) tea.Msg {
		return splashTickMsg{time: t}
	})
}

func (s *splashModel) totalDuration() time.Duration {
	return splashTotalLength
}

func (s *splashModel) Update(msg splashTickMsg) tea.Cmd {
	if !s.active {
		return nil
	}
	s.now = msg.time
	s.tickCount++

	if s.now.Sub(s.startTime) >= s.totalDuration() {
		s.active = false
		return nil
	}

	return tea.Tick(s.tickInterval, func(t time.Time) tea.Msg {
		return splashTickMsg{time: t}
	})
}

func (s *splashModel) HandleKeypress(msg tea.KeyMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	s.active = false
	return nil
}

func (s *splashModel) currentLetter(t time.Time) int {
	elapsed := t.Sub(s.startTime)
	if elapsed < 0 {
		return 0
	}
	idx := int(elapsed / s.letterDuration)
	if idx >= len(letterPatterns) {
		return len(letterPatterns) - 1
	}
	return idx
}

func (s *splashModel) Render() string {
	now := s.now
	if now.IsZero() {
		now = s.startTime
		if now.IsZero() {
			now = time.Now()
		}
	}

	elapsed := now.Sub(s.startTime)
	if elapsed < 0 {
		elapsed = 0
	}
	currentIdx := int(elapsed / s.letterDuration)

	solidStyle := lipgloss.NewStyle().Foreground(kit.CurrentTheme.Focus).Bold(true)
	midStyle := lipgloss.NewStyle().Foreground(kit.AdaptiveColor{Dark: "#00B4D8", Light: "#0077B6"})
	dimStyle := lipgloss.NewStyle().Foreground(kit.AdaptiveColor{Dark: "#005F73", Light: "#90E0EF"})
	hintStyle := lipgloss.NewStyle().Foreground(kit.CurrentTheme.TextDim)

	artLines := make([]string, letterRows)

	for r := 0; r < letterRows; r++ {
		var rowParts []string
		for i, pattern := range letterPatterns {
			if i > 0 {
				rowParts = append(rowParts, strings.Repeat(" ", letterSpacing))
			}

			if i < currentIdx {
				// Letter fully resolved
				var lineBuilder strings.Builder
				patternRunes := []rune(pattern[r])
				for c := 0; c < len(patternRunes); c++ {
					if patternRunes[c] == '█' {
						lineBuilder.WriteString(solidStyle.Render("█"))
					} else {
						lineBuilder.WriteRune(' ')
					}
				}
				rowParts = append(rowParts, lineBuilder.String())
			} else if i > currentIdx {
				// Letter not yet reached
				rowParts = append(rowParts, strings.Repeat(" ", letterCols))
			} else {
				// Letter currently dissolving in
				letterElapsed := elapsed - time.Duration(i)*s.letterDuration
				progress := float64(letterElapsed) / float64(s.letterDuration)
				if progress < 0 {
					progress = 0
				} else if progress > 1 {
					progress = 1
				}

				var lineBuilder strings.Builder
				patternRunes := []rune(pattern[r])
				for c := 0; c < len(patternRunes); c++ {
					isPixel := patternRunes[c] == '█'
					hash := ((r*13 + c*37 + i*59) ^ 0x5a) % 100
					threshold := float64(hash) / 135.0 // ~0.0 to 0.74

					if isPixel {
						if progress < threshold {
							flicker := (s.tickCount + r*3 + c*7) % 6
							if flicker == 0 && progress > threshold*0.3 {
								lineBuilder.WriteString(dimStyle.Render("░"))
							} else {
								lineBuilder.WriteRune(' ')
							}
						} else {
							stage := (progress - threshold) / (1.0 - threshold)
							if stage < 0.25 {
								lineBuilder.WriteString(dimStyle.Render("░"))
							} else if stage < 0.55 {
								lineBuilder.WriteString(dimStyle.Render("▒"))
							} else if stage < 0.85 {
								lineBuilder.WriteString(midStyle.Render("▓"))
							} else {
								lineBuilder.WriteString(solidStyle.Render("█"))
							}
						}
					} else {
						// Space area - slight flicker during early dissolve
						if progress < 0.5 {
							flicker := (s.tickCount + r*11 + c*17 + i*23) % 19
							if flicker == 1 {
								lineBuilder.WriteString(dimStyle.Render("·"))
							} else {
								lineBuilder.WriteRune(' ')
							}
						} else {
							lineBuilder.WriteRune(' ')
						}
					}
				}
				rowParts = append(rowParts, lineBuilder.String())
			}
		}
		artLines[r] = strings.Join(rowParts, "")
	}

	hintText := hintStyle.Render("press any key to skip")
	totalArtWidth := len(letterPatterns)*letterCols + (len(letterPatterns)-1)*letterSpacing

	// Center horizontally
	padLeft := 0
	if s.width > totalArtWidth {
		padLeft = (s.width - totalArtWidth) / 2
	}
	leftMargin := strings.Repeat(" ", padLeft)

	for r := 0; r < letterRows; r++ {
		artLines[r] = leftMargin + artLines[r]
	}

	// Center hint text horizontally
	hintWidth := lipgloss.Width(hintText)
	hintPadLeft := 0
	if s.width > hintWidth {
		hintPadLeft = (s.width - hintWidth) / 2
	}
	hintLine := strings.Repeat(" ", hintPadLeft) + hintText

	// Center vertically
	contentHeight := letterRows + 2 + 1 // art + blank lines + hint
	padTop := 0
	if s.height > contentHeight {
		padTop = (s.height - contentHeight) / 2
	}

	var output strings.Builder
	for i := 0; i < padTop; i++ {
		output.WriteString("\n")
	}
	output.WriteString(strings.Join(artLines, "\n"))
	output.WriteString("\n\n")
	output.WriteString(hintLine)

	return output.String()
}
