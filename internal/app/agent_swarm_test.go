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
