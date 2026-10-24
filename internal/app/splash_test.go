package app

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestNewSplashModel(t *testing.T) {
	s := newSplashModel(80, 24)
	if !s.IsActive() {
		t.Fatal("expected new splash model to be active")
	}
	if s.width != 80 || s.height != 24 {
		t.Fatalf("expected 80x24, got %dx%d", s.width, s.height)
	}
	if s.letterDuration != 4*time.Second/3 {
		t.Fatalf("expected ~1.33s letter duration, got %v", s.letterDuration)
	}
}

func TestSplashResize(t *testing.T) {
	s := newSplashModel(80, 24)
	s.Resize(120, 40)
	if s.width != 120 || s.height != 40 {
		t.Fatalf("expected 120x40 after resize, got %dx%d", s.width, s.height)
	}
}

func TestSplashKeypressDismiss(t *testing.T) {
	s := newSplashModel(80, 24)

	// Regular key skips
	cmd := s.HandleKeypress(tea.KeyPressMsg{Code: tea.KeySpace})
	if s.IsActive() {
		t.Fatal("expected space key to dismiss splash")
	}
	if cmd != nil {
		t.Fatalf("expected nil cmd on skip, got %v", cmd)
	}

	// New splash for Ctrl+C
	s2 := newSplashModel(80, 24)
	cmd2 := s2.HandleKeypress(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd2 == nil {
		t.Fatal("expected tea.Quit command on ctrl+c, got nil")
	}
}

func TestSplashSequenceAndTiming(t *testing.T) {
	s := newSplashModel(80, 24)
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.startTime = baseTime

	// At t = 0s: letter 0 ('P') in progress
	if idx := s.currentLetter(baseTime); idx != 0 {
		t.Fatalf("at t=0s expected letter 0, got %d", idx)
	}

	// At t = 1.0s: letter 0 still in progress
	if idx := s.currentLetter(baseTime.Add(1000 * time.Millisecond)); idx != 0 {
		t.Fatalf("at t=1.0s expected letter 0, got %d", idx)
	}

	// At t = 1.5s: letter 1 ('C') in progress
	if idx := s.currentLetter(baseTime.Add(1500 * time.Millisecond)); idx != 1 {
		t.Fatalf("at t=1.5s expected letter 1, got %d", idx)
	}

	// At t = 3.0s: letter 2 ('B') in progress
	if idx := s.currentLetter(baseTime.Add(3000 * time.Millisecond)); idx != 2 {
		t.Fatalf("at t=3.0s expected letter 2, got %d", idx)
	}

	// Update at t = 4.0s (end): should deactivate splash
	cmd := s.Update(splashTickMsg{time: baseTime.Add(4000 * time.Millisecond)})
	if s.IsActive() {
		t.Fatal("expected splash to deactivate after 4s")
	}
	if cmd != nil {
		t.Fatalf("expected nil cmd after finish, got %v", cmd)
	}
}

func TestSplashRenderOutput(t *testing.T) {
	s := newSplashModel(80, 24)
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.startTime = baseTime

	// Render frame midway
	s.now = baseTime.Add(2000 * time.Millisecond) // 'P' fully resolved, 'C' resolving
	rendered := s.Render()

	if rendered == "" {
		t.Fatal("expected non-empty rendered string")
	}

	// Should contain solid blocks from resolved letter 'P'
	if !strings.Contains(rendered, "█") {
		t.Fatal("expected rendered output to contain block characters (█)")
	}

	// Should contain skip hint
	if !strings.Contains(strings.ToLower(rendered), "skip") {
		t.Fatal("expected rendered output to contain skip hint")
	}
}
