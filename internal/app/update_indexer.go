package app

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/indexer"
)

type indexingProgressMsg struct {
	Current int
	Total   int
	File    string
}

type indexingDoneMsg struct {
	Total int
	err   error
}

func waitForIndexing(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		if ch == nil {
			return nil
		}
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (m *model) startIndexing() tea.Cmd {
	if m.conv.Indexing.Active {
		m.conv.AddNotice("Code indexing is already in progress.")
		return nil
	}

	m.conv.Indexing = conv.IndexingState{
		Active: true,
	}
	m.indexingCh = make(chan tea.Msg, 100)
	ch := m.indexingCh
	cwd := m.env.CWD

	go func() {
		eng := indexer.Default()
		if eng == nil || eng.Root != cwd {
			var err error
			eng, err = indexer.NewEngine(cwd)
			if err != nil {
				ch <- indexingDoneMsg{err: err}
				close(ch)
				return
			}
			indexer.SetDefault(eng)
		}

		var totalFiles int
		var lastUpdate time.Time
		err := eng.IndexAll(context.Background(), func(current, total int, path string) {
			totalFiles = total
			now := time.Now()
			if now.Sub(lastUpdate) >= 50*time.Millisecond || current == total {
				lastUpdate = now
				select {
				case ch <- indexingProgressMsg{Current: current, Total: total, File: path}:
				default:
				}
			}
		})
		ch <- indexingDoneMsg{Total: totalFiles, err: err}
		close(ch)
	}()

	return tea.Batch(m.conv.Spinner.Tick, waitForIndexing(m.indexingCh))
}
