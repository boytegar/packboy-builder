package kit

import (
	"fmt"
	"os"

	"charm.land/lipgloss/v2"
)

// AdaptiveColor picks a Light or Dark color based on the detected terminal
// background. It implements color.Color (resolving at render time against the
// global background mode), so it drops into lipgloss styles directly — it
// replaces the lipgloss.AdaptiveColor that v1 provided and v2 removed.
type AdaptiveColor struct {
	Light, Dark string
}

// RGBA implements color.Color by resolving to the Light or Dark variant.
func (a AdaptiveColor) RGBA() (r, g, b, alpha uint32) {
	hex := a.Light
	if IsDarkBackground() {
		hex = a.Dark
	}
	return lipgloss.Color(hex).RGBA()
}

type Theme struct {
	Muted     AdaptiveColor
	Accent    AdaptiveColor
	Primary   AdaptiveColor
	AI        AdaptiveColor
	Separator AdaptiveColor

	// Focus is the single vivid brand accent (teal). It is reserved for the
	// "you are here" affordances — the selected-row bar, the input caret, the
	// active tab — so focus reads consistently and the brand mark from the
	// splash carries into the live UI. Everything else stays in the cool-gray
	// ramp; Focus is the only saturated hue, used sparingly.
	Focus AdaptiveColor

	Text         AdaptiveColor
	TextDim      AdaptiveColor
	TextBright   AdaptiveColor
	TextDisabled AdaptiveColor

	Success   AdaptiveColor
	Error     AdaptiveColor
	Warning   AdaptiveColor
	SuccessBg AdaptiveColor
	ErrorBg   AdaptiveColor

	// The *BgStrong pair marks the changed span inside a diff row — a step
	// more saturated than SuccessBg/ErrorBg so the eye lands on the words
	// that actually changed within an added/removed line.
	SuccessBgStrong AdaptiveColor
	ErrorBgStrong   AdaptiveColor

	Border     AdaptiveColor
	Background AdaptiveColor
}

var CurrentTheme = TokyoNightDeepTheme

// darkModeVal caches the resolved background mode. It defaults to dark and is
// updated by InitTheme. IsDarkBackground stays cheap (it is consulted for every
// styled color), so it never performs a live terminal query — that happens once
// in InitTheme for the "auto" theme.
var darkModeVal = true

func InitTheme(t string) {
	switch t {
	case "light":
		darkModeVal = false
		CurrentTheme = CatppuccinLatteTheme
	case "dark":
		darkModeVal = true
		CurrentTheme = TokyoNightDeepTheme
	case "auto":
		darkModeVal = detectDarkBackground()
		if darkModeVal {
			CurrentTheme = TokyoNightDeepTheme
		} else {
			CurrentTheme = CatppuccinLatteTheme
		}
	default:
		if p, ok := GetPreset(t); ok {
			darkModeVal = p.IsDark
			CurrentTheme = p.Theme
		}
	}
}

// detectDarkBackground queries the terminal for its background color. lipgloss
// v2 dropped the global SetHasDarkBackground/HasDarkBackground accessors in
// favor of an explicit query; default to dark if the terminal doesn't answer.
func detectDarkBackground() bool {
	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
}

// ResolveTheme ensures a theme is configured.
// If configuredTheme is empty, it opens the interactive selector.
// Returns true if the user quit the selector without choosing.
func ResolveTheme(configuredTheme string, saveTheme func(string) error) (userQuit bool, err error) {
	if configuredTheme == "" {
		chosen, err := RunThemeSelector()
		if err != nil {
			return false, fmt.Errorf("theme selection failed: %w", err)
		}
		if chosen == "" {
			return true, nil
		}
		configuredTheme = chosen
		_ = saveTheme(configuredTheme)
	}
	InitTheme(configuredTheme)
	return false, nil
}

func IsDarkBackground() bool {
	return darkModeVal
}
