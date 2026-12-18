package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/app/kit/suggest"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/subagent"
)

type testThinkingProvider struct {
	efforts []string
	def     string
}

func (p *testThinkingProvider) Stream(context.Context, llm.CompletionOptions) <-chan llm.StreamChunk {
	ch := make(chan llm.StreamChunk)
	close(ch)
	return ch
}

func (p *testThinkingProvider) ListModels(context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}

func (p *testThinkingProvider) Name() string { return "test" }

func (p *testThinkingProvider) ThinkingEfforts(string) []string {
	out := make([]string, len(p.efforts))
	copy(out, p.efforts)
	return out
}

func (p *testThinkingProvider) DefaultThinkingEffort(string) string { return p.def }

func TestCtrlTCyclesThinkingEffort(t *testing.T) {
	m := &model{}
	m.env.LLMProvider = &testThinkingProvider{
		efforts: []string{llm.EffortNone, llm.EffortLow, llm.EffortMedium, llm.EffortHigh},
		def:     llm.EffortNone,
	}
	m.env.CurrentModel = &llm.CurrentModelInfo{ModelID: "test-model", Provider: llm.OpenAI}

	cmd, handled := m.handleTextareaShortcut(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if !handled {
		t.Fatal("Ctrl+T was not handled")
	}
	if cmd != nil {
		t.Fatal("Ctrl+T should update the model label without a status message")
	}
	if m.env.ThinkingEffort != llm.EffortLow {
		t.Fatalf("ThinkingEffort = %q, want %s", m.env.ThinkingEffort, llm.EffortLow)
	}
	if m.userInput.Provider.StatusMessage != "" {
		t.Fatalf("StatusMessage = %q, want empty", m.userInput.Provider.StatusMessage)
	}
	if m.conv.ShowTasks {
		t.Fatal("Ctrl+T should not toggle the task panel")
	}
}

func TestCtrlTUsesCachedModelReasoningMetadata(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store, err := llm.NewStore()
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if err := store.CacheModels(llm.OpenAI, llm.AuthSubscription, []llm.ModelInfo{{
		ID:        "dynamic-model",
		Reasoning: llm.NewReasoningCapability([]string{"low", "ultra"}, "low"),
	}}); err != nil {
		t.Fatalf("CacheModels() error = %v", err)
	}

	m := &model{}
	m.env.store = store
	m.env.LLMProvider = &testThinkingProvider{
		efforts: []string{"high"},
		def:     "high",
	}
	m.env.CurrentModel = &llm.CurrentModelInfo{
		ModelID:    "dynamic-model",
		Provider:   llm.OpenAI,
		AuthMethod: llm.AuthSubscription,
	}

	cmd, handled := m.handleTextareaShortcut(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if !handled || cmd != nil {
		t.Fatal("Ctrl+T should be handled without a status timer")
	}
	if m.env.ThinkingEffort != "ultra" {
		t.Fatalf("ThinkingEffort = %q, want dynamic next effort ultra", m.env.ThinkingEffort)
	}
}

func TestModelsShortcut(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct {
		name        string
		value       string
		suggestions bool
		streaming   bool
		key         rune
		wantOpen    bool
		wantValue   string
	}{
		{name: "exact with suggestion", value: "/models", suggestions: true, key: tea.KeyEnter, wantOpen: true},
		{name: "highlighted suggestion", value: "/mo", suggestions: true, key: tea.KeyEnter, wantOpen: true},
		{name: "without suggestion", value: "/models", key: tea.KeyEnter, wantOpen: true},
		{name: "while streaming", value: "/models", streaming: true, key: tea.KeyEnter, wantOpen: true},
		{name: "tab only completes", value: "/mo", suggestions: true, key: tea.KeyTab, wantValue: "/models "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := modelForCtrlC(t)
			m.env.Width, m.env.Height = 80, 24
			m.userInput = input.New(t.TempDir(), 80, func(string) []suggest.Suggestion {
				return []suggest.Suggestion{{Name: "models"}}
			}, input.SelectorDeps{})
			m.conv.Stream.Active = tc.streaming
			m.userInput.Textarea.SetValue(tc.value)
			if tc.suggestions {
				m.userInput.Suggestions.UpdateSuggestions(tc.value)
			}

			if _, handled := m.routeKeypress(tea.KeyPressMsg{Code: tc.key}); !handled {
				t.Fatal("key was not handled")
			}
			if got := m.userInput.Provider.Selector.IsActive(); got != tc.wantOpen {
				t.Errorf("model picker active = %t, want %t", got, tc.wantOpen)
			}
			if got := m.userInput.Textarea.Value(); got != tc.wantValue {
				t.Errorf("composer = %q, want %q", got, tc.wantValue)
			}
			if m.userInput.Suggestions.IsVisible() || len(m.conv.Messages) != 0 || m.userInput.Queue.Len() != 0 || m.conv.Stream.Active != tc.streaming {
				t.Error("shortcut changed conversation/queue state or left suggestions visible")
			}
		})
	}
}

func TestSlashSuggestionEnter(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		m := modelForCtrlC(t)
		m.env.CWD = t.TempDir()
		m.services.Subagent = subagent.NewRegistry()
		m.userInput = input.New(m.env.CWD, 80, func(string) []suggest.Suggestion {
			return []suggest.Suggestion{{Name: "config"}}
		}, input.SelectorDeps{})
		m.conv.Stream.Active = streaming
		m.userInput.Textarea.SetValue("/conf")
		m.userInput.Suggestions.UpdateSuggestions("/conf")

		m.routeKeypress(tea.KeyPressMsg{Code: tea.KeyEnter})

		if m.userInput.Config.IsActive() != !streaming || m.userInput.Textarea.Value() != "" || len(m.conv.Messages) != 0 {
			t.Fatalf("streaming=%t: Enter should open or queue /config without leaving input or appending chat", streaming)
		}
		if streaming {
			item, ok := m.userInput.Queue.At(0)
			if !ok || item.Content != "/config" {
				t.Fatalf("expected resolved command in queue, got %+v", item)
			}
		}
	}
}

func TestAltTTogglesTaskPanel(t *testing.T) {
	m := &model{}

	_, handled := m.handleTextareaShortcut(tea.KeyPressMsg{Code: 't', Mod: tea.ModAlt})
	if !handled {
		t.Fatal("Alt+T was not handled")
	}
	if !m.conv.ShowTasks {
		t.Fatal("Alt+T should toggle the task panel")
	}
}
