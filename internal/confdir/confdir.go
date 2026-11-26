// Package confdir resolves the per-user and per-project configuration directory.
//
// confdir is a zero-dependency infrastructure leaf so every layer (including
// internal/log and internal/core) can import it without a layering violation.
package confdir

import (
	"path/filepath"
	"sync"
)

// Name is the configuration directory name.
const Name = ".pcb"

// Dir returns the configuration directory under root (root/.pcb).
func Dir(root string) string {
	return filepath.Join(root, Name)
}

// anchorRoot is the workspace root the app was launched in. It exists because
// the effective cwd drifts during a session: a Bash tool that ends in another
// directory reports that new cwd, and the app treats it as a workspace switch.
// Config writers anchored here cannot sprout a stray .pcb in every directory
// the agent walks through.
//
// Empty when unset, which leaves callers on their cwd-relative behaviour.
//
// Guarded because config writers read it while a session may re-anchor, and
// because it is process-global state that tests must be able to clear between
// cases.
var (
	anchorMu   sync.RWMutex
	anchorRoot string
)

// SetAnchor records the launch workspace root. An empty value clears the anchor
// so callers fall back to cwd-relative behaviour; tests rely on that to isolate
// themselves, and a startup path with a failed os.Getwd() must not anchor
// project config to "/".
func SetAnchor(root string) {
	anchorMu.Lock()
	defer anchorMu.Unlock()
	anchorRoot = root
}

// Anchor returns the launch workspace root, or "" when unset.
func Anchor() string {
	anchorMu.RLock()
	defer anchorMu.RUnlock()
	return anchorRoot
}

// Resolve returns anchor when one is set, and fallback otherwise. Use it where
// project config must not follow a drifted cwd.
func Resolve(fallback string) string {
	if root := Anchor(); root != "" {
		return root
	}
	return fallback
}
