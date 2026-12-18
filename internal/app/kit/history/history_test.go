package history

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadSkipsLegacyBareSlash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cwd := filepath.Join(home, "workspace")
	path := historyFilePath(cwd)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("first prompt\n/\n/help\n  /  \n"), 0o644); err != nil {
		t.Fatal(err)
	}

	want := []string{"first prompt", "/help"}
	if got := Load(cwd); !slices.Equal(got, want) {
		t.Fatalf("Load() = %q; want %q", got, want)
	}
}

func TestEscapeUnescapeRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"simple", "hello world"},
		{"newline", "line1\nline2"},
		{"backslash", `a\b`},
		{"backslash-n literal", `a\nb`},
		{"double backslash", `a\\b`},
		{"backslash before newline", "a\\\nb"},
		{"multiple newlines", "a\nb\nc"},
		{"trailing backslash", `end\`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			escaped := escapeEntry(tt.input)
			got := unescapeEntry(escaped)
			if got != tt.input {
				t.Errorf("roundtrip failed:\n  input:   %q\n  escaped: %q\n  got:     %q", tt.input, escaped, got)
			}
		})
	}
}
