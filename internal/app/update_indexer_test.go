package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/indexer"
)

func TestIndexingProgressFlow(t *testing.T) {
	tmpDir := t.TempDir()

	// Write a sample file so indexer has work to do
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	m := &model{
		env:  env{CWD: tmpDir, Width: 80, Height: 24, Ready: true},
		conv: conv.NewModel(80),
	}

	if m.needsSpinner() {
		t.Errorf("needsSpinner should be false initially")
	}

	// Start indexing
	cmd := m.startIndexing()
	if cmd == nil {
		t.Fatalf("startIndexing returned nil cmd")
	}

	if !m.conv.Indexing.Active {
		t.Errorf("expected Indexing.Active to be true")
	}

	if !m.needsSpinner() {
		t.Errorf("needsSpinner should be true while indexing is active")
	}

	// Verify progress message updates state
	m.Update(indexingProgressMsg{
		Current: 5,
		Total:   10,
		File:    "internal/indexer/scanner.go",
	})

	if m.conv.Indexing.Current != 5 || m.conv.Indexing.Total != 10 {
		t.Errorf("expected [5/10], got [%d/%d]", m.conv.Indexing.Current, m.conv.Indexing.Total)
	}

	// Verify view rendering includes indexing progress
	view := m.renderChatSection("", "")
	if !strings.Contains(view, "Indexing codebase [5/10]") {
		t.Errorf("view output does not contain progress line: %s", view)
	}

	// Finish indexing
	m.Update(indexingDoneMsg{
		Total: 10,
		err:   nil,
	})

	if m.conv.Indexing.Active {
		t.Errorf("expected Indexing.Active to be false after completion")
	}

	if len(m.conv.Messages) == 0 || !strings.Contains(m.conv.Messages[len(m.conv.Messages)-1].Content, "Codebase indexed successfully") {
		t.Errorf("expected completion notice in messages: %+v", m.conv.Messages)
	}

	// Wait for background goroutine to finish before tempdir cleanup
	if m.indexingCh != nil {
		for range m.indexingCh {
		}
	}

	// Cleanup indexer singleton
	if def := indexer.Default(); def != nil {
		_ = def.Close()
		indexer.SetDefault(nil)
	}
}
