package input

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/boytegar/packboy-builder/internal/command"
	"github.com/boytegar/packboy-builder/internal/skill"
)

func TestSlashDoesNotInvokeSkill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	reg := skill.NewRegistryForTest(map[string]*skill.Skill{
		"accessibility": {Name: "accessibility", State: skill.StateEnable},
	}, nil, nil)
	ctrl := NewSlashCommandController(SlashCommandEnv{
		Skill: reg, Command: &command.Registry{}, Input: &Model{},
		HandleSkillInvocation: func() tea.Cmd { t.Fatal("slash invoked a skill"); return nil },
	})
	got, _, handled := ctrl.Execute(context.Background(), "/accessibility")
	if !handled || !strings.Contains(got, "Unknown command: /accessibility") {
		t.Fatalf("handled=%t, result=%q", handled, got)
	}
}

func TestExtractSkillMentions(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "no mentions",
			input:    "regular message without skills",
			expected: nil,
		},
		{
			name:     "single mention",
			input:    "tolong gunakan @skill:accessibility untuk cek ini",
			expected: []string{"accessibility"},
		},
		{
			name:     "multiple mentions",
			input:    "coba @skill:accessibility dan @skill:security-review sekarang",
			expected: []string{"accessibility", "security-review"},
		},
		{
			name:     "deduplication",
			input:    "@skill:accessibility lalu @skill:accessibility lagi",
			expected: []string{"accessibility"},
		},
		{
			name:     "case-insensitive deduplication",
			input:    "@skill:Accessibility dan @skill:accessibility",
			expected: []string{"Accessibility"},
		},
		{
			name:     "namespaced skill",
			input:    "jalankan @skill:git:commit sekarang",
			expected: []string{"git:commit"},
		},
		{
			name:     "punctuation trailing",
			input:    "cek @skill:a, lalu @skill:b. apakah @skill:c? ya @skill:d!",
			expected: []string{"a", "b", "c", "d"},
		},
		{
			name:     "invalid mention format ignored",
			input:    "@skill: @other @file.txt",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractSkillMentions(tt.input)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("ExtractSkillMentions(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}

func TestResolveSkillMentions(t *testing.T) {
	tmpDir := t.TempDir()
	skillDir := filepath.Join(tmpDir, "skills", "a11y")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatal(err)
	}

	reg := skill.NewRegistryForTest(map[string]*skill.Skill{
		"accessibility": {
			Name:     "accessibility",
			State:    skill.StateEnable,
			SkillDir: skillDir,
		},
		"security-review": {
			Name:  "security-review",
			State: skill.StateActive,
		},
		"disabled-skill": {
			Name:  "disabled-skill",
			State: skill.StateDisable,
		},
		"git:commit": {
			Name:      "commit",
			Namespace: "git",
			State:     skill.StateEnable,
		},
	}, nil, nil)

	t.Run("resolves valid mentions", func(t *testing.T) {
		skills, _, err := ResolveSkillMentions(reg, []string{"accessibility", "security-review"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(skills) != 2 {
			t.Fatalf("expected 2 skills, got %d", len(skills))
		}
		if skills[0].FullName() != "accessibility" || skills[1].FullName() != "security-review" {
			t.Errorf("unexpected skills: %v, %v", skills[0].FullName(), skills[1].FullName())
		}
	})

	t.Run("resolves suffix match", func(t *testing.T) {
		skills, _, err := ResolveSkillMentions(reg, []string{"commit"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(skills) != 1 || skills[0].FullName() != "git:commit" {
			t.Errorf("expected git:commit, got %v", skills)
		}
	})

	t.Run("fails on unknown skill", func(t *testing.T) {
		_, _, err := ResolveSkillMentions(reg, []string{"accessibility", "non-existent"})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !strings.Contains(err.Error(), `"non-existent" not found`) {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("fails on disabled skill", func(t *testing.T) {
		_, _, err := ResolveSkillMentions(reg, []string{"disabled-skill"})
		if err == nil {
			t.Fatal("expected error for disabled skill")
		}
		if !strings.Contains(err.Error(), `"disabled-skill" not found`) {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}

func TestBuildSkillMentionsPrompt(t *testing.T) {
	tmpDir := t.TempDir()
	skillDir := filepath.Join(tmpDir, "test-skill")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	content := "---\nname: test-skill\ndescription: Test skill\n---\nDo this test task."
	if err := os.WriteFile(skillPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sk := &skill.Skill{
		Name:     "test-skill",
		FilePath: skillPath,
		SkillDir: skillDir,
		State:    skill.StateEnable,
	}

	reg := skill.NewRegistryForTest(map[string]*skill.Skill{
		"test-skill": sk,
	}, nil, nil)

	t.Run("empty skills returns user text", func(t *testing.T) {
		got := BuildSkillMentionsPrompt(reg, nil, "hello")
		if got != "hello" {
			t.Errorf("got %q, want 'hello'", got)
		}
	})

	t.Run("prepends skill invocation above user text", func(t *testing.T) {
		got := BuildSkillMentionsPrompt(reg, []*skill.Skill{sk}, "my prompt")
		if !strings.HasPrefix(got, "<skill-invocation name=\"test-skill\">") {
			t.Errorf("expected <skill-invocation> prefix, got: %q", got)
		}
		if !strings.HasSuffix(got, "my prompt") {
			t.Errorf("expected user text suffix, got: %q", got)
		}
		if !strings.Contains(got, "Do this test task.") {
			t.Errorf("expected skill instructions in prompt, got: %q", got)
		}
	})
}
