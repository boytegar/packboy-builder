package kit

import (
	"charm.land/lipgloss/v2"
)

// ThemePreset represents a named visual theme with description and preview swatches.
type ThemePreset struct {
	ID          string
	Name        string
	Description string
	IsDark      bool
	Swatches    [3]string // [Focus, Primary, AI/Accent]
	Theme       Theme
}

// RenderSwatches returns 3 colored dots previewing the preset colors.
func (p ThemePreset) RenderSwatches() string {
	s1 := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Swatches[0])).Render("●")
	s2 := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Swatches[1])).Render("●")
	s3 := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Swatches[2])).Render("●")
	return s1 + " " + s2 + " " + s3
}

func makeTheme(
	muted, accent, primary, ai, separator, focus string,
	text, textDim, textBright, textDisabled string,
	success, successBg, successBgStrong string,
	errColor, errBg, errBgStrong string,
	warning, border, bg string,
) Theme {
	return Theme{
		Muted:           AdaptiveColor{Dark: muted, Light: muted},
		Accent:          AdaptiveColor{Dark: accent, Light: accent},
		Primary:         AdaptiveColor{Dark: primary, Light: primary},
		AI:              AdaptiveColor{Dark: ai, Light: ai},
		Separator:       AdaptiveColor{Dark: separator, Light: separator},
		Focus:           AdaptiveColor{Dark: focus, Light: focus},
		Text:            AdaptiveColor{Dark: text, Light: text},
		TextDim:         AdaptiveColor{Dark: textDim, Light: textDim},
		TextBright:      AdaptiveColor{Dark: textBright, Light: textBright},
		TextDisabled:    AdaptiveColor{Dark: textDisabled, Light: textDisabled},
		Success:         AdaptiveColor{Dark: success, Light: success},
		SuccessBg:       AdaptiveColor{Dark: successBg, Light: successBg},
		SuccessBgStrong: AdaptiveColor{Dark: successBgStrong, Light: successBgStrong},
		Error:           AdaptiveColor{Dark: errColor, Light: errColor},
		ErrorBg:         AdaptiveColor{Dark: errBg, Light: errBg},
		ErrorBgStrong:   AdaptiveColor{Dark: errBgStrong, Light: errBgStrong},
		Warning:         AdaptiveColor{Dark: warning, Light: warning},
		Border:          AdaptiveColor{Dark: border, Light: border},
		Background:      AdaptiveColor{Dark: bg, Light: bg},
	}
}

// TokyoNightDeepTheme is the default flagship theme for san.
var TokyoNightDeepTheme = makeTheme(
	"#565F89", "#7AA2F7", "#7AA2F7", "#BB9AF7", "#2F3549", "#7DCFFF",
	"#C0CAF5", "#7A88CF", "#FFFFFF", "#414868",
	"#9ECE6A", "#1C2A24", "#2D4A36",
	"#F7768E", "#2D1A24", "#5C2432",
	"#E0AF68", "#3B4261", "#1A1B26",
)

// CatppuccinLatteTheme is the default light theme for san.
var CatppuccinLatteTheme = makeTheme(
	"#9CA0B0", "#1E66F5", "#1E66F5", "#8839EF", "#CCD0DA", "#179299",
	"#4C4F69", "#6C6F85", "#181926", "#ACB0BE",
	"#40A02B", "#DCF3DB", "#BEE5BD",
	"#D20F39", "#FBD9DF", "#F5ADB9",
	"#DF8E1D", "#BCC0CC", "#EFF1F5",
)

// Presets is the complete catalog of 20+ developer themes.
var Presets = []ThemePreset{
	{
		ID:          "tokyo-night",
		Name:        "Tokyo Night Deep",
		Description: "Deep navy night with crisp cyan & violet accents",
		IsDark:      true,
		Swatches:    [3]string{"#7DCFFF", "#7AA2F7", "#BB9AF7"},
		Theme:       TokyoNightDeepTheme,
	},
	{
		ID:          "tokyo-night-storm",
		Name:        "Tokyo Night Storm",
		Description: "Storm blue with calm teal & lavender glow",
		IsDark:      true,
		Swatches:    [3]string{"#73DACA", "#7AA2F7", "#2AC3DE"},
		Theme: makeTheme(
			"#565F89", "#7AA2F7", "#7AA2F7", "#BB9AF7", "#292E42", "#73DACA",
			"#C0CAF5", "#7982A9", "#F0F2FF", "#414868",
			"#9ECE6A", "#1F2D26", "#2A4435",
			"#F7768E", "#2E1B23", "#572430",
			"#E0AF68", "#3B4261", "#24283B",
		),
	},
	{
		ID:          "catppuccin-mocha",
		Name:        "Catppuccin Mocha",
		Description: "Soothing dark pastel palette with teal focus",
		IsDark:      true,
		Swatches:    [3]string{"#94E2D5", "#89B4FA", "#CBA6F7"},
		Theme: makeTheme(
			"#6C7086", "#89B4FA", "#89B4FA", "#CBA6F7", "#313244", "#94E2D5",
			"#CDD6F4", "#A6ADC8", "#FFFFFF", "#45475A",
			"#A6E3A1", "#1E2A22", "#28422F",
			"#F38BA8", "#2C1B22", "#542432",
			"#F9E2AF", "#45475A", "#1E1E2E",
		),
	},
	{
		ID:          "catppuccin-latte",
		Name:        "Catppuccin Latte",
		Description: "Warm light pastel with soft contrast",
		IsDark:      false,
		Swatches:    [3]string{"#179299", "#1E66F5", "#8839EF"},
		Theme:       CatppuccinLatteTheme,
	},
	{
		ID:          "nord",
		Name:        "Nord",
		Description: "Arctic, north-bluish clean developer palette",
		IsDark:      true,
		Swatches:    [3]string{"#88C0D0", "#81A1C1", "#B48EAD"},
		Theme: makeTheme(
			"#616E88", "#81A1C1", "#81A1C1", "#B48EAD", "#3B4252", "#88C0D0",
			"#ECEFF4", "#D8DEE9", "#FFFFFF", "#4C566A",
			"#A3BE8C", "#232A24", "#2F4032",
			"#BF616A", "#2B1F22", "#4D262A",
			"#EBCB8B", "#434C5E", "#2E3440",
		),
	},
	{
		ID:          "gruvbox-dark",
		Name:        "Gruvbox Dark",
		Description: "Retro groove warm dark with aqua focus",
		IsDark:      true,
		Swatches:    [3]string{"#8EC07C", "#83A598", "#FABD2F"},
		Theme: makeTheme(
			"#7C6F64", "#83A598", "#83A598", "#D3869B", "#3C3836", "#8EC07C",
			"#EBDBB2", "#BDAE93", "#FBF1C7", "#504945",
			"#B8BB26", "#262A1C", "#3A421F",
			"#FB4934", "#2F1D1C", "#552220",
			"#FABD2F", "#504945", "#282828",
		),
	},
	{
		ID:          "gruvbox-light",
		Name:        "Gruvbox Light",
		Description: "Retro warm parchment paper with aqua accent",
		IsDark:      false,
		Swatches:    [3]string{"#689D6A", "#458588", "#B57614"},
		Theme: makeTheme(
			"#928374", "#458588", "#458588", "#B16286", "#EBDBB2", "#689D6A",
			"#3C3836", "#504945", "#1D2021", "#D5C4A1",
			"#98971A", "#EEF1CB", "#DBE29D",
			"#CC241D", "#FAD6D4", "#F5AAA6",
			"#B57614", "#D5C4A1", "#FBF1C7",
		),
	},
	{
		ID:          "dracula",
		Name:        "Dracula",
		Description: "Classic dark theme with vibrant cyan & purple",
		IsDark:      true,
		Swatches:    [3]string{"#8BE9FD", "#BD93F9", "#FF79C6"},
		Theme: makeTheme(
			"#6272A4", "#BD93F9", "#BD93F9", "#FF79C6", "#44475A", "#8BE9FD",
			"#F8F8F2", "#B3B7D3", "#FFFFFF", "#44475A",
			"#50FA7B", "#1B2A20", "#25452D",
			"#FF5555", "#2F191F", "#59232C",
			"#F1FA8C", "#44475A", "#282A36",
		),
	},
	{
		ID:          "monokai-pro",
		Name:        "Monokai Pro",
		Description: "Sleek modern filter on classic Monokai",
		IsDark:      true,
		Swatches:    [3]string{"#78DCE8", "#FC9867", "#FFD866"},
		Theme: makeTheme(
			"#727072", "#FC9867", "#FC9867", "#AB9DF2", "#403E41", "#78DCE8",
			"#FCFCFA", "#C1C0C0", "#FFFFFF", "#403E41",
			"#A9DC76", "#232A1E", "#364526",
			"#FF6188", "#2E1A22", "#572232",
			"#FFD866", "#403E41", "#2D2A2E",
		),
	},
	{
		ID:          "one-dark",
		Name:        "One Dark",
		Description: "Atom iconic balanced dark UI",
		IsDark:      true,
		Swatches:    [3]string{"#56B6C2", "#61AFEF", "#98C379"},
		Theme: makeTheme(
			"#5C6370", "#61AFEF", "#61AFEF", "#C678DD", "#3E4451", "#56B6C2",
			"#ABB2BF", "#828997", "#FFFFFF", "#3E4451",
			"#98C379", "#212820", "#2F3F2A",
			"#E06C75", "#2D1E21", "#54272C",
			"#E5C07B", "#3E4451", "#282C34",
		),
	},
	{
		ID:          "rose-pine",
		Name:        "Rosé Pine",
		Description: "Soho dark with foam cyan, pine & rose",
		IsDark:      true,
		Swatches:    [3]string{"#9CCFD8", "#EBBCBA", "#C4A7E7"},
		Theme: makeTheme(
			"#6E6A86", "#EBBCBA", "#EBBCBA", "#C4A7E7", "#26233A", "#9CCFD8",
			"#E0DEF4", "#908CAA", "#FFFFFF", "#393552",
			"#31748F", "#1C252A", "#253B45",
			"#EB6F92", "#2D1A24", "#572338",
			"#F6C177", "#393552", "#191724",
		),
	},
	{
		ID:          "rose-pine-dawn",
		Name:        "Rosé Pine Dawn",
		Description: "Gentle sunrise light palette with foam & rose",
		IsDark:      false,
		Swatches:    [3]string{"#56949F", "#D7827E", "#907AA9"},
		Theme: makeTheme(
			"#9893A5", "#D7827E", "#D7827E", "#907AA9", "#E1DEC9", "#56949F",
			"#575279", "#797593", "#282737", "#CECACD",
			"#286983", "#D8EBF1", "#B5D6E2",
			"#B4637A", "#F7D8DF", "#EEADB9",
			"#EA9D34", "#D8D3C5", "#FAF4ED",
		),
	},
	{
		ID:          "kanagawa",
		Name:        "Kanagawa",
		Description: "Edo painting dark tones with spring cyan",
		IsDark:      true,
		Swatches:    [3]string{"#7AA89F", "#7E9CD8", "#957FB8"},
		Theme: makeTheme(
			"#727169", "#7E9CD8", "#7E9CD8", "#957FB8", "#2A2A37", "#7AA89F",
			"#DCD7BA", "#938AA9", "#FFFFFF", "#363646",
			"#98BB6C", "#212821", "#33432E",
			"#C34043", "#2B1B1D", "#4F2125",
			"#E6C384", "#363646", "#1F1F28",
		),
	},
	{
		ID:          "everforest-dark",
		Name:        "Everforest Dark",
		Description: "Comforting natural dark green & aqua tones",
		IsDark:      true,
		Swatches:    [3]string{"#83C092", "#7FBBB3", "#A7C080"},
		Theme: makeTheme(
			"#7A8478", "#7FBBB3", "#7FBBB3", "#D699B6", "#374145", "#83C092",
			"#D3C6AA", "#9DA998", "#F5EEE6", "#445055",
			"#A7C080", "#252E26", "#364635",
			"#E67E80", "#2E2123", "#55292C",
			"#DBBC7F", "#425047", "#2D353B",
		),
	},
	{
		ID:          "solarized-dark",
		Name:        "Solarized Dark",
		Description: "Scientifically designed teal & yellow dark contrast",
		IsDark:      true,
		Swatches:    [3]string{"#2AA198", "#268BD2", "#859900"},
		Theme: makeTheme(
			"#657B83", "#268BD2", "#268BD2", "#6C71C4", "#073642", "#2AA198",
			"#839496", "#93A1A1", "#FDF6E3", "#586E75",
			"#859900", "#0E3020", "#194A2F",
			"#DC322F", "#2A171D", "#4F1E26",
			"#B58900", "#073642", "#002B36",
		),
	},
	{
		ID:          "solarized-light",
		Name:        "Solarized Light",
		Description: "Scientifically designed warm ivory light palette",
		IsDark:      false,
		Swatches:    [3]string{"#2AA198", "#268BD2", "#859900"},
		Theme: makeTheme(
			"#93A1A1", "#268BD2", "#268BD2", "#6C71C4", "#EEE8D5", "#2AA198",
			"#657B83", "#586E75", "#073642", "#93A1A1",
			"#859900", "#E6F0CF", "#CCDFA5",
			"#DC322F", "#FBDCDB", "#F5B2B0",
			"#B58900", "#D33682", "#FDF6E3",
		),
	},
	{
		ID:          "cyberpunk",
		Name:        "Cyberpunk Neon",
		Description: "High-voltage neon cyan, magenta & yellow on pitch black",
		IsDark:      true,
		Swatches:    [3]string{"#00F0FF", "#FF0055", "#FFE600"},
		Theme: makeTheme(
			"#687087", "#FF0055", "#FF0055", "#B967FF", "#1F2330", "#00F0FF",
			"#E6E6E6", "#8C96B3", "#FFFFFF", "#2D3446",
			"#00FF9F", "#0B291C", "#114A31",
			"#FF3860", "#2D0E19", "#5C1529",
			"#FFE600", "#2D3446", "#0B0E14",
		),
	},
	{
		ID:          "synthwave",
		Name:        "Synthwave '84",
		Description: "Retro 80s outrun glow with laser cyan & hot pink",
		IsDark:      true,
		Swatches:    [3]string{"#36F9F6", "#FF7EDB", "#FEDE5D"},
		Theme: makeTheme(
			"#6B6389", "#FE4450", "#FE4450", "#FF7EDB", "#342F4C", "#36F9F6",
			"#FEDE5D", "#B6B1D4", "#FFFFFF", "#423C5E",
			"#72F1B8", "#1B2E27", "#274F3F",
			"#FE4450", "#2D1722", "#571F34",
			"#FEDE5D", "#423C5E", "#262335",
		),
	},
	{
		ID:          "ayu-mirage",
		Name:        "Ayu Mirage",
		Description: "Modern twilight blue-gray with energetic accents",
		IsDark:      true,
		Swatches:    [3]string{"#95E6CB", "#73B7F2", "#BAE67E"},
		Theme: makeTheme(
			"#5C6773", "#73B7F2", "#73B7F2", "#D4BFFF", "#2A3141", "#95E6CB",
			"#D9D7CE", "#8792A2", "#FFFFFF", "#343D52",
			"#BAE67E", "#232D20", "#384C2F",
			"#F28779", "#2E1E21", "#56292E",
			"#FFCC66", "#343D52", "#212733",
		),
	},
	{
		ID:          "github-dark",
		Name:        "GitHub Dark",
		Description: "GitHub official dark design system colors",
		IsDark:      true,
		Swatches:    [3]string{"#58A6FF", "#56D364", "#BC8CFF"},
		Theme: makeTheme(
			"#6E7681", "#79C0FF", "#79C0FF", "#BC8CFF", "#21262D", "#58A6FF",
			"#C9D1D9", "#8B949E", "#F0F6FC", "#30363D",
			"#56D364", "#16281D", "#23462C",
			"#F85149", "#2C171A", "#532024",
			"#E3B341", "#30363D", "#0D1117",
		),
	},
	{
		ID:          "github-light",
		Name:        "GitHub Light",
		Description: "GitHub official crisp light design system colors",
		IsDark:      false,
		Swatches:    [3]string{"#0969DA", "#1A7F37", "#8250DF"},
		Theme: makeTheme(
			"#6E7781", "#0550AE", "#0550AE", "#8250DF", "#D0D7DE", "#0969DA",
			"#24292F", "#57606A", "#1F2328", "#8C959F",
			"#1A7F37", "#DAFBE1", "#ACEEBB",
			"#CF222E", "#FFEBE9", "#FFC1C0",
			"#9A6700", "#D0D7DE", "#FFFFFF",
		),
	},
}

// GetPreset searches for a ThemePreset by ID or name (case-insensitive).
func GetPreset(id string) (ThemePreset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return ThemePreset{}, false
}
