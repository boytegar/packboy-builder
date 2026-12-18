package input

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/boytegar/packboy-builder/internal/command"
	"github.com/boytegar/packboy-builder/internal/skill"
)

func TestGraphNativeSlash(t *testing.T) {
	cwd := t.TempDir()
	commands := &command.Registry{}
	c := SlashCommandController{env: SlashCommandEnv{
		Cwd: cwd, Command: commands, Skill: skill.NewRegistryForTest(map[string]*skill.Skill{"graph": {Name: "graph"}}, nil, nil), Input: &Model{},
		HandleSkillInvocation: func() tea.Cmd { t.Fatal("graph used skill invocation"); return nil },
	}}
	if _, ok := commands.BuiltinNames()["graph"]; !ok {
		t.Error("missing native command registration")
	}
	got, cmd, handled := c.Execute(context.Background(), "/graph stats")
	if !handled || cmd != nil || !strings.Contains(got, "No graph yet") {
		t.Fatalf("result=%q cmd=%v handled=%v", got, cmd != nil, handled)
	}
}
