package conv

import (
	"fmt"
	"testing"

	"github.com/boytegar/packboy-builder/internal/core"
)

func TestAppendToLast(t *testing.T) {
	m := NewConversation()
	m.Stream.Active = true
	m.Append(core.ChatMessage{Role: core.RoleAssistant})

	m.AppendToLast("hello", "thinking1")
	m.AppendToLast(" world", " thinking2")

	if len(m.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(m.Messages))
	}
	if m.Messages[0].Content != "hello world" {
		t.Errorf("got content %q, want %q", m.Messages[0].Content, "hello world")
	}
	if m.Messages[0].Thinking != "thinking1 thinking2" {
		t.Errorf("got thinking %q, want %q", m.Messages[0].Thinking, "thinking1 thinking2")
	}
}

func BenchmarkAppendToLast(b *testing.B) {
	for i := 0; i < b.N; i++ {
		m := NewConversation()
		m.Stream.Active = true
		m.Append(core.ChatMessage{Role: core.RoleAssistant})
		for j := 0; j < 500; j++ {
			m.AppendToLast(fmt.Sprintf(" chunk %d", j), "")
		}
	}
}
