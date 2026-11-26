package confdir

import (
	"runtime"
	"sync"
	"testing"
)

func TestAnchorSurvivesConcurrentAccess(t *testing.T) {
	// anchorRoot is read on config-write paths while a session may be
	// re-anchoring. Unsynchronised access is a data race even when the value
	// rarely changes, so the accessors must be safe under -race.
	t.Cleanup(func() { SetAnchor("") })

	var start sync.WaitGroup
	start.Add(1)

	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		start.Wait()
		for i := 0; i < 20000; i++ {
			SetAnchor("/a")
			runtime.Gosched()
		}
	}()
	go func() {
		defer workers.Done()
		start.Wait()
		for i := 0; i < 20000; i++ {
			_ = Resolve("/fallback")
			_ = Anchor()
			runtime.Gosched()
		}
	}()
	start.Done()
	workers.Wait()
}

func TestSetAnchorEmptyClears(t *testing.T) {
	// Tests isolate themselves by clearing the anchor in t.Cleanup. If an empty
	// value is swallowed, the previous test's anchor leaks into the next one and
	// project config is written to the wrong directory.
	t.Cleanup(func() { SetAnchor("") })

	SetAnchor("/first")
	SetAnchor("")
	if got := Anchor(); got != "" {
		t.Errorf("Anchor() = %q after SetAnchor(\"\"), want \"\"", got)
	}
	if got := Resolve("/fallback"); got != "/fallback" {
		t.Errorf("Resolve() = %q after clearing, want the fallback", got)
	}
}
