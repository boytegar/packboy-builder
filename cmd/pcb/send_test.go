package main

import (
	"strings"
	"testing"
)

func TestResolveSend_EmptyFlagIsNoop(t *testing.T) {
	got, err := resolveSend("", false, "", func() string { return "unused" })
	if err != nil {
		t.Fatalf("resolveSend err = %v, want nil", err)
	}
	if got != "" {
		t.Fatalf("resolveSend = %q, want empty", got)
	}
}

func TestResolveSend_FlagValue(t *testing.T) {
	got, err := resolveSend("build the thing", false, "", func() string { return "" })
	if err != nil {
		t.Fatalf("resolveSend err = %v, want nil", err)
	}
	if got != "build the thing" {
		t.Fatalf("resolveSend = %q, want the flag value", got)
	}
}

func TestResolveSend_DashReadsStdin(t *testing.T) {
	readCalled := false
	got, err := resolveSend("-", false, "", func() string {
		readCalled = true
		return "  piped message  "
	})
	if err != nil {
		t.Fatalf("resolveSend err = %v, want nil", err)
	}
	if !readCalled {
		t.Fatal("--send - did not read stdin")
	}
	if got != "piped message" {
		t.Fatalf("resolveSend = %q, want trimmed piped message", got)
	}
}

func TestResolveSend_DashWithEmptyStdinIsError(t *testing.T) {
	_, err := resolveSend("-", false, "", func() string { return "" })
	if err == nil {
		t.Fatal("--send - with empty stdin must error, not submit an empty turn")
	}
	if !strings.Contains(err.Error(), "stdin") {
		t.Fatalf("error = %q, want it to mention stdin", err)
	}
}

func TestResolveSend_RejectsPrintMode(t *testing.T) {
	_, err := resolveSend("hi", true, "", func() string { return "" })
	if err == nil {
		t.Fatal("--send with -p must be rejected: print mode has no TUI to submit into")
	}
	if !strings.Contains(err.Error(), "--print") {
		t.Fatalf("error = %q, want it to name --print", err)
	}
}

// TestResolveSend_RejectsEmptyPrintFlag pins the -p "" case: print mode is
// selected by the flag being present, not by it carrying a prompt, so
// `pcb -p "" --send hi` (with stdin piped) must be rejected too.
func TestResolveSend_RejectsEmptyPrintFlag(t *testing.T) {
	_, err := resolveSend("hi", true, "", func() string { return "pipe data" })
	if err == nil {
		t.Fatal("--send with an explicitly empty -p must still be rejected")
	}
}

func TestResolveSend_RejectsPositional(t *testing.T) {
	_, err := resolveSend("hi", false, "positional msg", func() string { return "" })
	if err == nil {
		t.Fatal("--send with a positional message must be rejected (would submit two turns)")
	}
	if !strings.Contains(err.Error(), "positional") {
		t.Fatalf("error = %q, want it to name the positional message", err)
	}
}

// TestResolveSend_PrintPromptDoesNotConsumeStdin pins the stdin ownership
// contract: only `--send -` may read the pipe, because readStdin drains it and a
// second read would find nothing.
func TestResolveSend_PrintPromptDoesNotConsumeStdin(t *testing.T) {
	reads := 0
	_, err := resolveSend("plain", false, "", func() string {
		reads++
		return "data"
	})
	if err != nil {
		t.Fatalf("resolveSend err = %v, want nil", err)
	}
	if reads != 0 {
		t.Fatalf("resolveSend read stdin %d times for a non-\"-\" value, want 0", reads)
	}
}
