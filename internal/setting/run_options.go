// Package options defines configuration types shared across app and tui packages.
package setting

// RunOptions contains all options for running the application.
type RunOptions struct {
	Print     string // non-empty → non-interactive print mode
	Prompt    string // initial prompt for interactive TUI
	PluginDir string
	Persona   string // persona name to activate on startup
	Continue  bool   // resume most recent session
	Resume    bool   // open session selector or resume by ID
	ResumeID  string // specific session ID to resume

	// Yolo is the --yolo flag: request permission bypass for this launch only.
	// It enables bypass over the persisted bypassEnabled setting but is never
	// written back, so a later launch without the flag returns to the approving
	// default. A locked-out settings file (allowBypass: false) still wins; the
	// launch warns and continues rather than failing.
	Yolo bool
}
