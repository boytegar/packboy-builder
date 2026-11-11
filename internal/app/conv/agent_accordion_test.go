package conv

import (
	"strings"
	"testing"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
)

func TestAgentHeaderIncludesMode(t *testing.T) {
	call := core.ToolCall{ID: "a1", Name: "Agent", Input: `{"name":"Explorer","mode":"explore","description":"Read target"}`}
	got := stripANSI(RenderToolCalls(ToolCallsParams{ToolCalls: []core.ToolCall{call}, ResultMap: map[string]ToolResultData{}, PendingCalls: []core.ToolCall{call}, ActiveAgentCount: 1, Width: 100}))
	for _, want := range []string{"◆ Explorer [explore] · running"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered %q missing %q", got, want)
		}
	}
}

func TestAgentAccordionDefaultsByActiveCount(t *testing.T) {
	params := ToolCallsParams{ToolCallsExpanded: true}
	if !agentExpanded("a1", 0, false, params) {
		t.Fatal("single active agent must expand")
	}
	params.ActiveAgentCount = 3
	if agentExpanded("a1", 0, false, params) {
		t.Fatal("three active agents must collapse")
	}
	params.AgentAccordion = map[string]bool{"a1": true}
	if !agentExpanded("a1", 0, false, params) {
		t.Fatal("explicit override must expand")
	}
}

func TestCompletedAgentAutocollapsesAndShowsDuration(t *testing.T) {
	call := core.ToolCall{ID: "a1", Name: "Agent", Input: `{"name":"Explorer","mode":"explore","prompt":"Inspect files"}`}
	params := ToolCallsParams{
		ToolCalls: []core.ToolCall{call},
		ResultMap: map[string]ToolResultData{"a1": {
			ToolName: "Agent", Content: "done", Duration: 12 * time.Second,
		}},
		AgentAccordion: map[string]bool{}, Width: 100,
	}
	got := stripANSI(RenderToolCalls(params))
	if !strings.Contains(got, "◆ Explorer [explore] · done · 12s") {
		t.Fatalf("completed header missing status/duration: %q", got)
	}
	if strings.Contains(got, "Prompt:") {
		t.Fatalf("completed agent must autocollapse: %q", got)
	}
}
