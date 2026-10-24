package kit

import (
	"image/color"
	"math"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// isTrueColorSupported returns true if stdout supports truecolor and NO_COLOR is not set.
func isTrueColorSupported() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	p := colorprofile.Detect(os.Stdout, os.Environ())
	return p >= colorprofile.TrueColor
}

// ShimmerText renders text with a horizontal ping-pong gradient shimmer effect
// using CurrentTheme.Muted as the base and CurrentTheme.Text as the highlight peak.
func ShimmerText(text string, frame int) string {
	return ShimmerTextWithColors(text, frame, CurrentTheme.Muted, CurrentTheme.Text)
}

// ShimmerTextWithColors renders text with a horizontal ping-pong gradient shimmer effect
// between baseColor and peakColor.
//
// In truecolor terminals, a CIELAB linear blend sweeps across the text characters.
// In non-truecolor or NO_COLOR terminals, it falls back to bold/faint highlights.
func ShimmerTextWithColors(text string, frame int, baseColor, peakColor AdaptiveColor) string {
	runes := []rune(text)
	n := len(runes)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return lipgloss.NewStyle().Foreground(baseColor).Render(text)
	}

	// Smooth ping-pong wave: each frame advances the wave center by 0.5 characters
	// so the gradient sweeps with fluid sub-character resolution without jerky jumps.
	maxPos := float64(n - 1)
	totalSteps := 4 * (n - 1)
	idx := frame % totalSteps
	if idx < 0 {
		idx += totalSteps
	}
	pos := float64(idx) * 0.5
	if pos > maxPos {
		pos = 2*maxPos - pos
	}

	trueColor := isTrueColorSupported()
	var palette []color.Color
	if trueColor {
		palette = lipgloss.Blend1D(11, baseColor, peakColor)
	}

	var sb strings.Builder
	for i, r := range runes {
		dist := math.Abs(float64(i) - pos)
		if trueColor && len(palette) == 11 {
			factor := math.Max(0, 1.0-dist/2.5)
			step := int(math.Round(factor * 10))
			if step < 0 {
				step = 0
			} else if step > 10 {
				step = 10
			}
			sb.WriteString(lipgloss.NewStyle().Foreground(palette[step]).Render(string(r)))
		} else {
			// Non-truecolor fallback: bold at center, normal at neighbor, faint elsewhere.
			switch {
			case dist < 0.75:
				sb.WriteString(lipgloss.NewStyle().Foreground(peakColor).Bold(true).Render(string(r)))
			case dist < 1.75:
				sb.WriteString(lipgloss.NewStyle().Foreground(baseColor).Render(string(r)))
			default:
				sb.WriteString(lipgloss.NewStyle().Foreground(baseColor).Faint(true).Render(string(r)))
			}
		}
	}

	return sb.String()
}
