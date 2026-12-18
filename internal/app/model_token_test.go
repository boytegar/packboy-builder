package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/todo"
)

// The bottom-right ctx readout must reflect only the most recent infer call's
// full context, never a running sum across the turn's infer steps. Two
// consecutive OnTokenUsage calls (as happens around a tool loop): the second
// must fully replace the first, not accumulate on top of it.
func TestOnTokenUsageUsesLatestCallNotAccumulated(t *testing.T) {
	m := &model{}

	// First infer: a large cached prompt. ctx = full prompt (fresh + cached).
	m.OnTokenUsage(&core.InferResponse{Usage: core.Usage{
		InputTokens:     500,
		OutputTokens:    80,
		CacheReadTokens: 140000,
	}})
	if m.env.InputTokens != 140500 || m.env.OutputTokens != 80 {
		t.Fatalf("first update = in:%d out:%d, want in:140500 out:80", m.env.InputTokens, m.env.OutputTokens)
	}

	// Second infer in the same turn: ctx must become THIS call's full context,
	// not the sum of both calls (which would be 281800).
	m.OnTokenUsage(&core.InferResponse{Usage: core.Usage{
		InputTokens:     300,
		OutputTokens:    25,
		CacheReadTokens: 141000,
	}})
	if m.env.InputTokens != 141300 || m.env.OutputTokens != 25 {
		t.Fatalf("latest update = in:%d out:%d, want in:141300 out:25 (latest full context, not accumulated)", m.env.InputTokens, m.env.OutputTokens)
	}
}

func TestLatestModelSpeed(t *testing.T) {
	m := &model{}
	deepseek := &llm.CurrentModelInfo{ModelID: "deepseek", Provider: llm.DeepSeek}
	m.env.CurrentModel = deepseek
	if got := m.env.modelSpeed(); got != 0 {
		t.Fatalf("speed before any inference = %v, want 0", got)
	}
	m.OnTokenUsage(&core.InferResponse{
		Usage: core.Usage{InputTokens: 400, OutputTokens: 150}, InferDuration: 2 * time.Second,
	})
	if got := m.env.modelSpeed(); got != 75 {
		t.Fatalf("speed = %v, want 75", got)
	}
	m.env.CurrentModel = &llm.CurrentModelInfo{ModelID: "deepseek", Provider: llm.OpenAI}
	if got := m.env.modelSpeed(); got != 0 {
		t.Fatalf("speed for another provider = %v, want 0", got)
	}
	m.env.CurrentModel = deepseek
	m.OnTokenUsage(&core.InferResponse{Usage: core.Usage{OutputTokens: 150}})
	if got := m.env.modelSpeed(); got != 0 {
		t.Fatalf("speed without timing = %v, want 0", got)
	}
}

// The ctx readout must count the cached prompt (reported separately in
// Anthropic-style usage) so it reflects real window occupancy: the full prompt
// is fresh + cache read (cache creation is cost-only).
func TestOnTokenUsageCountsCachedPromptInContext(t *testing.T) {
	m := &model{}

	m.OnTokenUsage(&core.InferResponse{Usage: core.Usage{
		InputTokens:         500,
		OutputTokens:        80,
		CacheReadTokens:     140000,
		CacheCreationTokens: 1000,
	}})

	if want := 140500; m.env.InputTokens != want {
		t.Fatalf("context InputTokens = %d, want %d (fresh + cache read)", m.env.InputTokens, want)
	}
}

func TestResumeCommandForSessionRequiresPersistedTranscript(t *testing.T) {
	transcriptPath := filepath.Join(t.TempDir(), "session.jsonl")

	if got := resumeCommandForSession("session-1", transcriptPath); got != "" {
		t.Fatalf("resumeCommandForSession() = %q, want empty command for missing transcript", got)
	}

	if err := os.WriteFile(transcriptPath, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	if got := resumeCommandForSession("session-1", transcriptPath); got != "pcb -r session-1" {
		t.Fatalf("resumeCommandForSession() = %q, want pcb -r session-1", got)
	}
}

func TestOnTokenUsageClearsCompactedStatusOnNextInfer(t *testing.T) {
	m := &model{}
	m.userInput.Provider.StatusMessage = "compacted"

	m.OnTokenUsage(&core.InferResponse{Usage: core.Usage{InputTokens: 400, OutputTokens: 25}})

	if m.userInput.Provider.StatusMessage != "" {
		t.Fatalf("StatusMessage = %q, want compacted badge cleared on next infer", m.userInput.Provider.StatusMessage)
	}
}

// ResetContextDisplay zeroes the bottom-right context readout (latest infer
// call's input/output) so a post-compaction transitional frame doesn't show
// stale occupancy until the next infer.
func TestResetContextDisplayZeroesContextReadout(t *testing.T) {
	m := &model{}
	m.env.InputTokens = 1200
	m.env.OutputTokens = 80

	m.env.ResetContextDisplay()

	if m.env.InputTokens != 0 || m.env.OutputTokens != 0 {
		t.Fatalf("context display reset = in:%d out:%d, want zeros", m.env.InputTokens, m.env.OutputTokens)
	}
}

// OnAgentMessage observes the agent's MessageEvent echoes only — every path
// that hands a user message to the agent (idle submit, queue release, cron
// prompt, async hook) appends to m.conv at the call site. The echo must be a
// strict no-op or the conversation double-displays.
func TestOnAgentMessageIsNoOpForUserEcho(t *testing.T) {
	m := &model{
		userInput: input.Model{Queue: input.NewQueue()},
		conv:      conv.NewModel(80),
		services:  services{Tracker: todo.NewStore()},
	}

	_ = m.OnAgentMessage(core.UserMessage("anything", nil))

	if len(m.conv.Messages) != 0 {
		t.Fatalf("conv messages = %d, want 0 (echo must not append)", len(m.conv.Messages))
	}
}
