package subagent

import (
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/setting"
)

// TestGetAgentsSection_CompactOneLinePerAgent locks the compact rendering
// contract: one line per agent, name + description only. The former
// "Use when:" and "Tools:" continuation lines were removed because the
// directory is embedded in the Agent tool's schema description, which is
// re-sent on every request — the measured cost was 6679 B for 49 agents.
func TestGetAgentsSection_CompactOneLinePerAgent(t *testing.T) {
	r := NewRegistry()
	r.Register(&AgentConfig{
		Name:        "reviewer",
		Description: "Reviews changes",
		WhenToUse:   "a diff needs review",
		AllowTools:  ToolList{{Name: "Read"}, {Name: "Bash", Pattern: "git diff*"}},
	})
	r.Register(&AgentConfig{
		Name:        "implementer",
		Description: "Implements changes",
	})

	section := r.GetAgentsSection()

	if !strings.Contains(section, "- implementer: Implements changes") {
		t.Errorf("missing compact entry for implementer; got:\n%s", section)
	}
	if !strings.Contains(section, "- reviewer: Reviews changes") {
		t.Errorf("missing compact entry for reviewer; got:\n%s", section)
	}
	for _, banned := range []string{"\n  Use when: ", "\n  Tools: "} {
		if strings.Contains(section, banned) {
			t.Errorf("compact section must not emit %q; got:\n%s", banned, section)
		}
	}
	if n := strings.Count(section, "\n- "); n != 2 {
		t.Errorf("expected exactly one line per agent (2), got %d:\n%s", n, section)
	}
	if !strings.HasPrefix(section, "Available agents for the Agent tool:\n\n- ") {
		t.Errorf("header should be followed by a blank line then entries; got:\n%s", section)
	}
}

// TestGetAgentsSection_EmptyAndOrdering covers the empty-registry guard and
// the stable alphabetical order the compact renderer must preserve.
func TestGetAgentsSection_EmptyAndOrdering(t *testing.T) {
	empty := NewRegistry()
	if got := empty.GetAgentsSection(); got != "" {
		t.Errorf("empty registry section = %q, want \"\"", got)
	}

	r := NewRegistry()
	r.Register(&AgentConfig{Name: "zeta", Description: "z"})
	r.Register(&AgentConfig{Name: "alpha", Description: "a"})
	section := r.GetAgentsSection()
	if strings.Index(section, "alpha") > strings.Index(section, "zeta") {
		t.Errorf("section should be alphabetical; got:\n%s", section)
	}
}

// TestGetAgentsSection_DisabledOmitted keeps the disabled-agent filter intact
// under the new renderer.
func TestGetAgentsSection_DisabledOmitted(t *testing.T) {
	r := NewRegistry()
	r.Register(&AgentConfig{Name: "reviewer", Description: "Reviews changes"})
	r.Register(&AgentConfig{Name: "implementer", Description: "Implements changes"})
	r.LoadPersona([]string{"reviewer"})

	section := r.GetAgentsSection()
	if strings.Contains(section, "implementer") {
		t.Errorf("disabled agent should be omitted; got:\n%s", section)
	}
	if !strings.Contains(section, "reviewer") {
		t.Errorf("allowed agent should be listed; got:\n%s", section)
	}
}

func TestGetAgentsSectionForMode_FiltersWriteAgents(t *testing.T) {
	r := NewRegistry()
	r.Register(&AgentConfig{
		Name:           "explorer",
		Description:    "Exploration agent",
		PermissionMode: PermissionExplore,
	})
	r.Register(&AgentConfig{
		Name:           "researcher",
		Description:    "Research agent",
		PermissionMode: PermissionExplore,
	})
	r.Register(&AgentConfig{
		Name:           "implementer",
		Description:    "Implementation agent",
		PermissionMode: PermissionAcceptEdits,
		AllowWrite:     true,
	})
	r.Register(&AgentConfig{
		Name:           "tester",
		Description:    "Test agent",
		PermissionMode: PermissionAcceptEdits,
		AllowWrite:     true,
	})
	r.Register(&AgentConfig{
		Name:           "worker",
		Description:    "General worker",
		PermissionMode: PermissionAcceptEdits,
		AllowWrite:     true,
	})

	// In Default mode (ModeNormal): write agents are excluded
	normalSection := r.GetAgentsSectionForMode(setting.ModeNormal)
	if !strings.Contains(normalSection, "explorer") {
		t.Errorf("explorer should be present in default mode; got:\n%s", normalSection)
	}
	if !strings.Contains(normalSection, "researcher") {
		t.Errorf("researcher should be present in default mode; got:\n%s", normalSection)
	}
	if strings.Contains(normalSection, "implementer") {
		t.Errorf("implementer must be filtered out in default mode; got:\n%s", normalSection)
	}
	if strings.Contains(normalSection, "tester") {
		t.Errorf("tester must be filtered out in default mode; got:\n%s", normalSection)
	}
	if strings.Contains(normalSection, "worker") {
		t.Errorf("worker must be filtered out in default mode; got:\n%s", normalSection)
	}

	// In Swarm mode (ModeSwarm): all agents are included
	swarmSection := r.GetAgentsSectionForMode(setting.ModeSwarm)
	if !strings.Contains(swarmSection, "implementer") {
		t.Errorf("implementer should be present in swarm mode; got:\n%s", swarmSection)
	}
	if !strings.Contains(swarmSection, "tester") {
		t.Errorf("tester should be present in swarm mode; got:\n%s", swarmSection)
	}
	if !strings.Contains(swarmSection, "worker") {
		t.Errorf("worker should be present in swarm mode; got:\n%s", swarmSection)
	}
	if !strings.Contains(swarmSection, "explorer") {
		t.Errorf("explorer should be present in swarm mode; got:\n%s", swarmSection)
	}
}
