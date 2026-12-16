package app

import (
	"strings"
	"testing"
)

func TestSwarmPersonaOverlayBoundsSubagentScope(t *testing.T) {
	persona := swarmPersonaOverlay()
	for _, want := range []string{
		"write_paths",
		"one writer per file",
		"primary target",
		"stop condition",
	} {
		if !strings.Contains(persona.Rules, want) {
			t.Errorf("swarm rules missing %q", want)
		}
	}
}

func TestSwarmPersonaOverlayUsesFixedRoles(t *testing.T) {
	persona := swarmPersonaOverlay()
	for _, want := range []string{
		"explorer", "planner", "implementer", "reviewer",
	} {
		if !strings.Contains(persona.Behavior, want) {
			t.Errorf("swarm behavior missing %q", want)
		}
	}
	for _, want := range []string{
		"foreground results", "verify before reporting",
	} {
		if !strings.Contains(persona.Rules, want) {
			t.Errorf("swarm rules missing %q", want)
		}
	}
}
