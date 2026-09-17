package subagent

import (
	"strings"
	"testing"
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
