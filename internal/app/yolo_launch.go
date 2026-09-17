package app

// applyLaunchYolo turns on bypass-permissions for this launch only, in response
// to the --yolo CLI flag. It returns a notice to surface to the user, or "" when
// the flag was honored silently.
//
// Two deliberate differences from the /yolo slash command (applyYoloMode):
//
//   - It never persists. /yolo on writes bypassEnabled to ~/.pcb/settings.json;
//     --yolo is a per-launch override, so a later plain `pcb` launch is back to
//     the approving default and a resume must re-request the flag. Persisting
//     here would silently make every future launch auto-accept tool calls.
//   - A locked-out launch warns instead of failing. `allowBypass: false` still
//     wins (bypass is not enabled), but --yolo never aborts the launch: the flag
//     is emitted by automation (e.g. a Maestro worker argv) and a hard failure
//     would leave the session's pane empty rather than merely un-bypassed.
//
// Bypass stays orthogonal to the operation mode, exactly as the slash command
// treats it, so this does not touch OperationMode.
func (m *model) applyLaunchYolo() string {
	if !m.services.Setting.AllowBypass() {
		return "--yolo ignored: bypass permissions is locked out (allowBypass: false in settings.json)."
	}
	m.env.SessionPermissions.SetBypass(true)
	return ""
}
