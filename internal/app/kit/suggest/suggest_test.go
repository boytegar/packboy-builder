package suggest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileSuggestionsRefreshForNewMention(t *testing.T) {
	cwd := t.TempDir()
	oldPath := filepath.Join(cwd, "old.txt")
	if err := os.WriteFile(oldPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	state := NewState(nil)
	state.SetCwd(cwd)
	state.UpdateSuggestions("@old")
	if got := state.GetSelected(); got != "old.txt" {
		t.Fatalf("initial suggestion = %q, want old.txt", got)
	}

	if err := os.Remove(oldPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cwd, "new-folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join("new-folder", "new.txt")
	if err := os.WriteFile(filepath.Join(cwd, newPath), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	// Typing within the same mention uses the existing scan.
	state.UpdateSuggestions("@old.txt")
	if got := state.GetSelected(); got != "old.txt" {
		t.Fatalf("suggestion within the same mention = %q, want old.txt", got)
	}

	state.Hide()
	state.UpdateSuggestions("@")
	if got := state.fileSuggestions; len(got) != 2 || got[0].Path != "new-folder" || !got[0].IsDir || got[1].Path != newPath || got[1].IsDir {
		t.Fatalf("suggestions after reopening = %+v, want new-folder and %s only", got, newPath)
	}

	if err := os.Remove(filepath.Join(cwd, newPath)); err != nil {
		t.Fatal(err)
	}
	state.UpdateSuggestions("@new-folder and @new.txt")
	if state.IsVisible() {
		t.Fatalf("next mention still suggests removed path: %+v", state.fileSuggestions)
	}
}

func TestSkillSuggestions(t *testing.T) {
	matcher := func(query string) []Suggestion {
		return nil
	}

	state := NewState(matcher)
	state.SetSkillProvider(func() []SkillItem {
		return []SkillItem{
			{Name: "accessibility", Description: "Web accessibility audit"},
			{Name: "git:commit", Description: "Git commit guidelines"},
			{Name: "golang-patterns", Description: "Go idiomatic patterns"},
		}
	})

	t.Run("at sign shows skills", func(t *testing.T) {
		state.UpdateSuggestions("hello @")
		if !state.IsVisible() {
			t.Fatal("expected suggestions to be visible")
		}
		selected := state.GetSelected()
		if !strings.HasPrefix(selected, "skill:") {
			t.Errorf("expected skill selection, got %q", selected)
		}
	})

	t.Run("at skill prefix filters skills only", func(t *testing.T) {
		state.UpdateSuggestions("@skill:")
		if !state.IsVisible() {
			t.Fatal("expected suggestions to be visible")
		}
		if len(state.fileSuggestions) != 3 {
			t.Fatalf("expected 3 skills, got %d", len(state.fileSuggestions))
		}
	})

	t.Run("at skill query filters matching skill", func(t *testing.T) {
		state.UpdateSuggestions("@skill:access")
		if !state.IsVisible() {
			t.Fatal("expected suggestions to be visible")
		}
		if len(state.fileSuggestions) != 1 {
			t.Fatalf("expected 1 skill, got %d", len(state.fileSuggestions))
		}
		if state.fileSuggestions[0].Path != "skill:accessibility" {
			t.Errorf("expected skill:accessibility, got %q", state.fileSuggestions[0].Path)
		}
		if state.GetSelected() != "skill:accessibility" {
			t.Errorf("GetSelected() = %q, want 'skill:accessibility'", state.GetSelected())
		}
	})
}
