package app

import (
	"testing"

	"github.com/boytegar/packboy-builder/internal/setting"
)

// sendModel reuses the yolo test harness (it builds the minimal model
// applyRunOptions needs) and gives it a conversation so the initial-prompt path
// can be observed.
func sendModel(t *testing.T) *model {
	t.Helper()
	return launchYoloModel(t, true, nil)
}

func TestApplyRunOptionsSendSetsInitialPrompt(t *testing.T) {
	m := sendModel(t)

	if err := m.applyRunOptions(setting.RunOptions{Send: "do the thing"}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if m.env.InitialPrompt != "do the thing" {
		t.Fatalf("InitialPrompt = %q, want the --send message", m.env.InitialPrompt)
	}
}

// TestApplyRunOptionsSendWinsOverPrompt pins the fallback ordering for callers
// that bypass the CLI guard (which rejects both together): Send is applied last,
// so it is the one that submits.
func TestApplyRunOptionsSendWinsOverPrompt(t *testing.T) {
	m := sendModel(t)

	if err := m.applyRunOptions(setting.RunOptions{Prompt: "positional", Send: "flagged"}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if m.env.InitialPrompt != "flagged" {
		t.Fatalf("InitialPrompt = %q, want the --send value to win", m.env.InitialPrompt)
	}
}

func TestApplyRunOptionsWithoutSendLeavesPromptAlone(t *testing.T) {
	m := sendModel(t)

	if err := m.applyRunOptions(setting.RunOptions{Prompt: "positional"}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if m.env.InitialPrompt != "positional" {
		t.Fatalf("InitialPrompt = %q, want the positional message", m.env.InitialPrompt)
	}
}
