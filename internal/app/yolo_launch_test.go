package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/setting"
)

// launchYoloModel builds a model minimal enough for applyRunOptions with only
// the Yolo option set: no plugin dir, no prompt, no persona, no session resume.
func launchYoloModel(t *testing.T, allowBypass bool, persisted *bool) *model {
	t.Helper()
	m := yoloModel(t, allowBypass, setting.ModeNormal)
	m.conv = conv.NewModel(defaultWidth)
	if persisted != nil {
		m.env.ApplyPersistedBypass(*persisted)
	}
	return m
}

func TestApplyRunOptionsYoloEnablesBypass(t *testing.T) {
	m := launchYoloModel(t, true, nil)

	if err := m.applyRunOptions(setting.RunOptions{Yolo: true}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if !m.env.SessionPermissions.IsBypass() {
		t.Fatal("--yolo did not enable bypass permissions")
	}
	if m.env.OperationMode != setting.ModeNormal {
		t.Fatalf("--yolo changed the operation mode to %v, want Normal (bypass is orthogonal)", m.env.OperationMode)
	}
}

func TestApplyRunOptionsWithoutYoloLeavesBypassAlone(t *testing.T) {
	off := false
	m := launchYoloModel(t, true, &off)

	if err := m.applyRunOptions(setting.RunOptions{Prompt: "hi"}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if m.env.SessionPermissions.IsBypass() {
		t.Fatal("a launch without --yolo enabled bypass")
	}

	on := true
	m2 := launchYoloModel(t, true, &on)
	if err := m2.applyRunOptions(setting.RunOptions{Prompt: "hi"}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if !m2.env.SessionPermissions.IsBypass() {
		t.Fatal("a launch without --yolo revoked the user's persisted bypass")
	}
}

func TestApplyRunOptionsYoloRespectsAllowBypassLockout(t *testing.T) {
	m := launchYoloModel(t, false, nil)

	if err := m.applyRunOptions(setting.RunOptions{Yolo: true}); err != nil {
		t.Fatalf("locked-out --yolo must warn and continue, got err = %v", err)
	}
	if m.env.SessionPermissions.IsBypass() {
		t.Fatal("locked-out --yolo enabled bypass anyway")
	}

	// applyRunOptions must not surface an error (a hard failure would leave an
	// automation-owned pane empty); the warning is what it emits instead.
	if notice := m.applyLaunchYolo(); !strings.Contains(notice, "locked out") {
		t.Fatalf("locked-out notice = %q, want locked-out text", notice)
	}
}

// TestApplyRunOptionsYoloIsPerLaunchOnly pins the contract the Maestro adapter
// relies on: the flag is a per-launch override, never a persisted setting, so a
// restart drops back to the approving default until --yolo is passed again.
func TestApplyRunOptionsYoloIsPerLaunchOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	m := launchYoloModel(t, true, nil)
	if err := m.applyRunOptions(setting.RunOptions{Yolo: true}); err != nil {
		t.Fatalf("applyRunOptions err = %v", err)
	}
	if !m.env.SessionPermissions.IsBypass() {
		t.Fatal("--yolo did not enable bypass permissions")
	}

	if _, err := os.Stat(filepath.Join(home, ".pcb", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("--yolo must not persist to settings.json (stat err = %v)", err)
	}
}
