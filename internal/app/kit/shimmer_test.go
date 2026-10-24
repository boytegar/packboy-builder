package kit

import (
	"os"
	"regexp"
	"testing"
)

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b\]8;;[^\x1b]*\x1b\\`)

func stripANSI(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

func TestShimmerTextEmptyAndSingle(t *testing.T) {
	if got := ShimmerText("", 0); got != "" {
		t.Errorf("ShimmerText(\"\") = %q, want empty", got)
	}

	single := ShimmerText("A", 5)
	if stripANSI(single) != "A" {
		t.Errorf("ShimmerText(\"A\") text = %q, want \"A\"", stripANSI(single))
	}
}

func TestShimmerTextPreservesPlainText(t *testing.T) {
	texts := []string{
		"Thinking...",
		"thinking…",
		"Processing request",
		"短いテキスト",
	}

	for _, text := range texts {
		for frame := -5; frame <= 25; frame++ {
			rendered := ShimmerText(text, frame)
			plain := stripANSI(rendered)
			if plain != text {
				t.Errorf("frame %d: stripANSI(%q) = %q, want %q", frame, rendered, plain, text)
			}
		}
	}
}

func TestShimmerTextFallbackNoColor(t *testing.T) {
	orig := os.Getenv("NO_COLOR")
	defer os.Setenv("NO_COLOR", orig)

	os.Setenv("NO_COLOR", "1")
	rendered := ShimmerText("Thinking...", 2)
	plain := stripANSI(rendered)
	if plain != "Thinking..." {
		t.Errorf("got %q, want \"Thinking...\"", plain)
	}
}

func TestShimmerTextAnimationCycle(t *testing.T) {
	text := "Thinking..."
	// With 11 runes and 0.5-char resolution, cycle is 4 * (11 - 1) = 40 frames.
	f0 := ShimmerText(text, 0)
	f1 := ShimmerText(text, 1)
	f10 := ShimmerText(text, 10)
	f40 := ShimmerText(text, 40)

	if f0 == f1 {
		t.Errorf("frame 0 and frame 1 should have different render styles")
	}
	if f0 == f10 {
		t.Errorf("frame 0 and frame 10 should have different render styles")
	}
	if f0 != f40 {
		t.Errorf("frame 40 (full cycle) should match frame 0 style")
	}
}
