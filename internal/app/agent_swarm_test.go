package app

import (
	"strings"
	"testing"
)

func TestSwarmPersonaOverlayBoundsSubagentScope(t *testing.T) {
	persona := swarmPersonaOverlay()
	for _, want := range []string{
		"**Subagent scope is bounded**",
		"at most three directly-related files",
		"exact target/fallback file path(s)",
		"a stop condition",
	} {
		if !strings.Contains(persona.Behavior, want) {
			t.Errorf("swarm behavior missing %q", want)
		}
	}
}

func TestSwarmPersonaOverlayPrefersManyBoundedSubagents(t *testing.T) {
	persona := swarmPersonaOverlay()
	for _, want := range []string{
		"Many bounded subagents beat one broad subagent",
		"Four to six parallel bounded units",
		"tool-use budget",
		"no-progress guard",
	} {
		if !strings.Contains(persona.Behavior, want) {
			t.Errorf("swarm behavior missing %q", want)
		}
	}
	for _, want := range []string{
		"Prefer more subagents over one large subagent",
		"more than ~3 related files",
	} {
		if !strings.Contains(persona.Rules, want) {
			t.Errorf("swarm rules missing %q", want)
		}
	}
}
