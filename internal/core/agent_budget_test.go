package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// scriptedCallLLM replays a fixed sequence of tool calls, one per inference
// step, and ends the turn with plain text once the script runs out. Used to pin
// the breadth guards (tool-use budget, no-progress) which are about how many
// calls a turn makes, not how many steps it takes.
type scriptedCallLLM struct {
	calls  []ToolCall
	issued int
}

func (s *scriptedCallLLM) InputLimit() int { return 0 }

func (s *scriptedCallLLM) Infer(_ context.Context, _ InferRequest) (<-chan Chunk, error) {
	ch := make(chan Chunk, 1)
	var resp *InferResponse
	if s.issued < len(s.calls) {
		tc := s.calls[s.issued]
		s.issued++
		resp = &InferResponse{
			Content:    "step",
			StopReason: StopToolUse,
			ToolCalls:  []ToolCall{tc},
		}
	} else {
		resp = &InferResponse{Content: "final report", StopReason: StopEndTurn}
	}
	go func() {
		defer close(ch)
		ch <- Chunk{Done: true, Response: resp}
	}()
	return ch, nil
}

// namedTool is a no-op tool under an arbitrary name, so tests can exercise the
// read-only exemption without a real Read implementation.
type namedTool struct{ name string }

func (n namedTool) Name() string        { return n.name }
func (n namedTool) Description() string { return "no-op" }
func (n namedTool) Schema() ToolSchema  { return ToolSchema{Name: n.name} }
func (n namedTool) Execute(context.Context, map[string]any) (string, error) {
	return "done", nil
}

// failingTool always returns an error. Retrying a broken tool is the most
// realistic no-progress loop there is, so the guards have to see these attempts.
type failingTool struct{ name string }

func (f failingTool) Name() string        { return f.name }
func (f failingTool) Description() string { return "always fails" }
func (f failingTool) Schema() ToolSchema  { return ToolSchema{Name: f.name} }
func (f failingTool) Execute(context.Context, map[string]any) (string, error) {
	return "", errors.New("boom")
}

func newBudgetAgent(t *testing.T, llm LLM, cfg Config) *agent {
	t.Helper()
	cfg.ID = "budget-test"
	cfg.LLM = llm
	cfg.System = NewSystem()
	if cfg.Tools == nil {
		cfg.Tools = NewTools(namedTool{name: "Edit"}, namedTool{name: "Read"})
	}
	ag := NewAgent(cfg).(*agent)
	ag.SetMessages([]Message{UserMessage("go", nil)})
	go func() {
		for range ag.Outbox() {
		}
	}()
	return ag
}

func sameCall(name, input string) []ToolCall {
	return []ToolCall{{ID: "call-1", Name: name, Input: input}}
}

func repeatCalls(name, input string, n int) []ToolCall {
	var out []ToolCall
	for i := 0; i < n; i++ {
		out = append(out, ToolCall{ID: "call-1", Name: name, Input: input})
	}
	return out
}

func TestToolBudgetStopsTurnWithPartialReport(t *testing.T) {
	llm := &scriptedCallLLM{calls: repeatCalls("Edit", `{"file_path":"a.go"}`, 10)}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 3, MaxRepeatedCalls: 99})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopToolBudget {
		t.Fatalf("StopReason = %q, want %q", result.StopReason, StopToolBudget)
	}
	if result.ToolUses != 3 {
		t.Errorf("ToolUses = %d, want 3 (the budget)", result.ToolUses)
	}
	if result.Steps != 3 {
		t.Errorf("Steps = %d, want 3 — the guard fires at the batch where the budget is met", result.Steps)
	}
	// The partial report is what makes the abort survivable: the parent gets
	// the model's own last text rather than an empty result.
	if result.Content == "" {
		t.Error("Content is empty; budget stop must preserve the model's last output")
	}
	if len(result.Messages) == 0 {
		t.Error("Messages empty; the partial conversation must be persisted")
	}
}

func TestToolBudgetUnsetIsUnlimited(t *testing.T) {
	llm := &scriptedCallLLM{calls: repeatCalls("Edit", `{"file_path":"a.go"}`, 6)}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 0, MaxRepeatedCalls: 99, MaxSteps: 10})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopEndTurn {
		t.Fatalf("StopReason = %q, want %q", result.StopReason, StopEndTurn)
	}
	if result.ToolUses != 6 {
		t.Errorf("ToolUses = %d, want 6", result.ToolUses)
	}
}

func TestRepeatedIdenticalCallAbortsAsNoProgress(t *testing.T) {
	llm := &scriptedCallLLM{calls: repeatCalls("Edit", `{"file_path":"a.go"}`, 10)}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 99, MaxRepeatedCalls: 3})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopNoProgress {
		t.Fatalf("StopReason = %q, want %q", result.StopReason, StopNoProgress)
	}
	if result.ToolUses != 3 {
		t.Errorf("ToolUses = %d, want 3 (tolerance reached on the third repeat)", result.ToolUses)
	}
}

func TestAlternatingCallsAreNotNoProgress(t *testing.T) {
	llm := &scriptedCallLLM{calls: []ToolCall{
		{ID: "c1", Name: "Edit", Input: `{"file_path":"a.go"}`},
		{ID: "c2", Name: "Edit", Input: `{"file_path":"b.go"}`},
		{ID: "c3", Name: "Edit", Input: `{"file_path":"a.go"}`},
		{ID: "c4", Name: "Edit", Input: `{"file_path":"b.go"}`},
	}}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 99, MaxRepeatedCalls: 2})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopEndTurn {
		t.Fatalf("StopReason = %q, want %q — only *consecutive* identical calls count", result.StopReason, StopEndTurn)
	}
}

func TestReadOnlyCallsAreExemptFromNoProgress(t *testing.T) {
	llm := &scriptedCallLLM{calls: repeatCalls("Read", `{"file_path":"a.go"}`, 6)}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 99, MaxRepeatedCalls: 2, MaxSteps: 10})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopEndTurn {
		t.Fatalf("StopReason = %q, want %q — re-reading a file is legitimate", result.StopReason, StopEndTurn)
	}
}

func TestNoProgressToleranceResetsPerTurn(t *testing.T) {
	llm := &scriptedCallLLM{calls: []ToolCall{
		{ID: "c1", Name: "Edit", Input: `{"file_path":"a.go"}`},
		{ID: "c2", Name: "Edit", Input: `{"file_path":"a.go"}`},
	}}
	ag := newBudgetAgent(t, llm, Config{MaxToolUses: 99, MaxRepeatedCalls: 3})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	first, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	if first.StopReason != StopEndTurn {
		t.Fatalf("first turn StopReason = %q, want %q", first.StopReason, StopEndTurn)
	}

	llm.calls = []ToolCall{
		{ID: "c3", Name: "Edit", Input: `{"file_path":"a.go"}`},
		{ID: "c4", Name: "Edit", Input: `{"file_path":"a.go"}`},
	}
	llm.issued = 0
	second, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("second turn: %v", err)
	}
	if second.StopReason != StopEndTurn {
		t.Fatalf("second turn StopReason = %q, want %q — the repeat counter must not carry across turns",
			second.StopReason, StopEndTurn)
	}
}

func TestFailedToolCallsCountTowardNoProgress(t *testing.T) {
	// A tool that always errors is retried, not "used": it must still trip the
	// no-progress guard, otherwise a broken tool loops until max_steps.
	llm := &scriptedCallLLM{calls: repeatCalls("Edit", `{"file_path":"a.go"}`, 50)}
	cfg := Config{MaxToolUses: 99, MaxRepeatedCalls: 3, MaxSteps: 50}
	cfg.Tools = NewTools(failingTool{name: "Edit"})
	ag := newBudgetAgent(t, llm, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopNoProgress {
		t.Fatalf("StopReason = %q, want %q — a failing tool must not bypass the guard",
			result.StopReason, StopNoProgress)
	}
	if result.Steps >= 50 {
		t.Errorf("Steps = %d, want far below max_steps; the guard never fired", result.Steps)
	}
}

func TestFailedToolCallsCountTowardToolBudget(t *testing.T) {
	// Budget counts attempts, not successes: an always-failing tool is exactly
	// the runaway a breadth cap exists to stop.
	llm := &scriptedCallLLM{calls: repeatCalls("Edit", `{"file_path":"a.go"}`, 50)}
	cfg := Config{MaxToolUses: 4, MaxRepeatedCalls: 99, MaxSteps: 50}
	cfg.Tools = NewTools(failingTool{name: "Edit"})
	ag := newBudgetAgent(t, llm, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		t.Fatalf("ThinkAct returned error: %v", err)
	}
	if result.StopReason != StopToolBudget {
		t.Fatalf("StopReason = %q, want %q — attempts must consume the budget",
			result.StopReason, StopToolBudget)
	}
}

func TestSearchToolsAreExemptFromNoProgress(t *testing.T) {
	// Grep/Glob are read-only like Read: re-running the same query after an edit
	// is legitimate, so they must not trip the repeat guard.
	for _, name := range []string{"Grep", "Glob"} {
		t.Run(name, func(t *testing.T) {
			llm := &scriptedCallLLM{calls: repeatCalls(name, `{"pattern":"x"}`, 6)}
			cfg := Config{MaxToolUses: 99, MaxRepeatedCalls: 2, MaxSteps: 10}
			cfg.Tools = NewTools(namedTool{name: name})
			ag := newBudgetAgent(t, llm, cfg)

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			result, err := ag.ThinkAct(ctx)
			if err != nil {
				t.Fatalf("ThinkAct returned error: %v", err)
			}
			if result.StopReason != StopEndTurn {
				t.Fatalf("%s StopReason = %q, want %q — read-only search is exempt",
					name, result.StopReason, StopEndTurn)
			}
		})
	}
}
