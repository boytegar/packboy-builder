package app

import (
	"testing"

	"github.com/boytegar/packboy-builder/internal/agent"
	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/subagent"
	"github.com/boytegar/packboy-builder/internal/todo"
)

// mcpSyncModel builds a model with a live agent session and a streaming turn,
// which is the state startup MCP auto-connect lands in seconds after launch.
func mcpSyncModel(t *testing.T) (*model, *agent.Session) {
	t.Helper()
	sess := &agent.Session{}
	if err := sess.Start(agent.BuildParams{
		Provider: &restartStubProvider{requests: make(chan []core.Message, 1)},
		ModelID:  "m",
	}, nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	m := &model{
		services: services{Agent: sess},
		conv:     conv.NewModel(80),
	}
	m.conv.Stream.Active = true
	return m, sess
}

// An MCP server connecting mid-turn must not tear down the agent. Startup
// auto-connect fires one MCPToolsSyncedMsg per configured server; the old
// handler stopped the session on each one, killing the launch turn (and, when it
// landed before Session.Send ran, dropping the user's message entirely).
// ensureAgentSession rebuilds on toolset drift at the next turn, so the eager
// stop bought nothing.
func TestMCPToolsSyncedDoesNotStopAgentMidTurn(t *testing.T) {
	m, sess := mcpSyncModel(t)
	defer sess.Stop()

	if _, cmd := m.Update(input.MCPToolsSyncedMsg{ServerName: "context7"}); cmd != nil {
		// A cmd is fine; only the session surviving matters.
		_ = cmd
	}

	if !sess.Active() {
		t.Fatal("MCPToolsSyncedMsg stopped the agent session mid-turn")
	}
	if !m.conv.Stream.Active {
		t.Fatal("MCPToolsSyncedMsg cleared the streaming state")
	}
}

// The sync message must be inert even with no turn running: the rebuild belongs
// to ensureAgentSession's drift check, not to this event.
func TestMCPToolsSyncedLeavesIdleAgentRunning(t *testing.T) {
	m, sess := mcpSyncModel(t)
	defer sess.Stop()
	m.conv.Stream.Active = false

	m.Update(input.MCPToolsSyncedMsg{ServerName: "gortex"})

	if !sess.Active() {
		t.Fatal("MCPToolsSyncedMsg stopped an idle agent session")
	}
}

// A message handed to a session that has already stopped must be reported, not
// silently swallowed, and the recovered turn must come back to the user with its
// phantom transcript row removed.
func TestAgentSendDroppedReturnsTurnToTextarea(t *testing.T) {
	m := &model{
		env:       env{Width: 80, Height: 24},
		conv:      conv.NewModel(80),
		userInput: input.New(t.TempDir(), 80, nil, input.SelectorDeps{}),
		services: services{
			// No Start: Send finds no live agent, which is the drop path.
			Agent:    &agent.Session{},
			Subagent: subagent.NewRegistry(),
			Tracker:  todo.NewStore(),
		},
	}

	const content = "explain this repo"
	m.conv.Append(core.ChatMessage{Role: core.RoleUser, Content: content})

	// The send goroutine's return value is the trigger; run the handler directly
	// with what it would carry.
	m.handleAgentSendDropped(agentSendDroppedMsg{content: content})

	if got := m.userInput.Textarea.Value(); got != content {
		t.Fatalf("textarea = %q, want the undelivered content %q", got, content)
	}
	for _, msg := range m.conv.Messages {
		if msg.Role == core.RoleUser && msg.Content == content {
			t.Fatal("undelivered user row left in the transcript; a resubmit would render it twice")
		}
	}
}

// DropUncommittedTrailingUser must never reach into committed scrollback, and
// must only remove the exact row it was asked about.
func TestDropUncommittedTrailingUserGuards(t *testing.T) {
	c := conv.NewModel(80)
	c.Append(core.ChatMessage{Role: core.RoleUser, Content: "committed"})
	c.CommittedCount = len(c.Messages)

	if c.DropUncommittedTrailingUser("committed") {
		t.Fatal("dropped a committed row")
	}
	if len(c.Messages) != 1 {
		t.Fatalf("messages = %d, want the committed row kept", len(c.Messages))
	}

	c.Append(core.ChatMessage{Role: core.RoleUser, Content: "other"})
	if c.DropUncommittedTrailingUser("different") {
		t.Fatal("dropped a row whose content did not match")
	}
	if !c.DropUncommittedTrailingUser("other") {
		t.Fatal("did not drop the matching uncommitted row")
	}
	if len(c.Messages) != 1 {
		t.Fatalf("messages = %d, want only the committed row", len(c.Messages))
	}
}
