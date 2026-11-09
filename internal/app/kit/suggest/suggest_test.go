package suggest

import (
	"strings"
	"testing"
)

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
