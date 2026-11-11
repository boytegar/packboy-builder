package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/core"
)

// agentAccordionModel builds a minimal model carrying one assistant message
// with two agent tool calls — the smallest state the accordion keys act on.
func agentAccordionModel() *model {
	m := &model{env: env{Width: 80}, conv: conv.NewModel(80)}
	m.conv.Append(core.ChatMessage{
		Role: core.RoleAssistant,
		ToolCalls: []core.ToolCall{
			{ID: "a1", Name: "Agent", Input: `{"name":"One","mode":"explore","prompt":"first"}`},
			{ID: "a2", Name: "Agent", Input: `{"name":"Two","mode":"explore","prompt":"second"}`},
		},
	})
	return m
}

func TestAgentAccordionTabFocusesAndCycles(t *testing.T) {
	m := agentAccordionModel()

	if _, ok := m.handleTextareaShortcut(keyMsg("tab")); !ok {
		t.Fatal("tab must be claimed once agents exist")
	}
	if !m.conv.AgentFocused {
		t.Fatal("tab must enter agent focus")
	}
	first := m.conv.AgentFocus

	if _, ok := m.handleTextareaShortcut(keyMsg("tab")); !ok {
		t.Fatal("tab must keep cycling while focused")
	}
	if m.conv.AgentFocus == first {
		t.Fatal("tab must advance the focus index")
	}

	before := m.conv.AgentFocus
	m.handleTextareaShortcut(keyMsg("shift+tab"))
	if m.conv.AgentFocus == before {
		t.Fatal("shift+tab must move focus backwards")
	}
}

func TestAgentAccordionEnterTogglesFocusedAgent(t *testing.T) {
	m := agentAccordionModel()
	m.conv.AgentFocused = true
	m.conv.AgentFocus = 1

	if _, ok := m.handleTextareaShortcut(keyMsg("enter")); !ok {
		t.Fatal("enter must be claimed while an agent is focused")
	}
	if !m.conv.AgentAccordion["a2"] {
		t.Fatalf("enter must toggle the focused agent (a2); got %#v", m.conv.AgentAccordion)
	}

	m.handleTextareaShortcut(keyMsg("enter"))
	if m.conv.AgentAccordion["a2"] {
		t.Fatal("second enter must toggle the same agent back off")
	}
}

func TestAgentAccordionKeysIgnoreNonAgentCalls(t *testing.T) {
	m := &model{env: env{Width: 80}, conv: conv.NewModel(80)}
	m.conv.Append(core.ChatMessage{
		Role:      core.RoleAssistant,
		ToolCalls: []core.ToolCall{{ID: "r1", Name: "Read", Input: `{"file_path":"x"}`}},
	})
	if m.conv.AgentFocused {
		t.Fatal("fresh model must not be agent-focused")
	}
	if ids := m.agentCallIDs(); len(ids) != 0 {
		t.Fatalf("agentCallIDs = %#v, want empty", ids)
	}
	if _, ok := m.handleTextareaShortcut(keyMsg("tab")); ok {
		t.Fatal("tab must fall through when no agent calls exist")
	}
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{}
}
