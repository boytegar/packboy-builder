package kit

import (
	"testing"
)

func TestPresetsCatalog(t *testing.T) {
	if len(Presets) < 20 {
		t.Fatalf("expected at least 20 presets, got %d", len(Presets))
	}

	seen := make(map[string]bool)
	for _, p := range Presets {
		if p.ID == "" {
			t.Errorf("preset missing ID: %+v", p)
		}
		if p.Name == "" {
			t.Errorf("preset %q missing Name", p.ID)
		}
		if seen[p.ID] {
			t.Errorf("duplicate preset ID: %q", p.ID)
		}
		seen[p.ID] = true

		// Check swatches
		for i, s := range p.Swatches {
			if s == "" || s[0] != '#' {
				t.Errorf("preset %q swatch %d invalid: %q", p.ID, i, s)
			}
		}

		// Verify swatches rendering doesn't crash
		swatches := p.RenderSwatches()
		if swatches == "" {
			t.Errorf("preset %q rendered empty swatches", p.ID)
		}
	}
}

func TestGetPreset(t *testing.T) {
	tokyo, ok := GetPreset("tokyo-night")
	if !ok {
		t.Fatalf("tokyo-night preset not found")
	}
	if tokyo.Name != "Tokyo Night Deep" {
		t.Errorf("tokyo-night name = %q, want 'Tokyo Night Deep'", tokyo.Name)
	}
	if !tokyo.IsDark {
		t.Errorf("tokyo-night expected to be dark theme")
	}

	_, ok = GetPreset("non-existent")
	if ok {
		t.Errorf("expected non-existent preset to return false")
	}
}

func TestInitThemeWithPresets(t *testing.T) {
	InitTheme("tokyo-night")
	if !IsDarkBackground() {
		t.Errorf("expected dark background for tokyo-night")
	}
	if CurrentTheme.Background.Dark != "#1A1B26" {
		t.Errorf("expected tokyo-night bg #1A1B26, got %s", CurrentTheme.Background.Dark)
	}

	InitTheme("catppuccin-latte")
	if IsDarkBackground() {
		t.Errorf("expected light background for catppuccin-latte")
	}
	if CurrentTheme.Background.Light != "#EFF1F5" {
		t.Errorf("expected catppuccin-latte bg #EFF1F5, got %s", CurrentTheme.Background.Light)
	}

	// Reset to default
	InitTheme("dark")
	if !IsDarkBackground() {
		t.Errorf("expected dark background for dark")
	}
}
