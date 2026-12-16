package setting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoaderRejectsExternalAgentDefinitions(t *testing.T) {
	user, project := t.TempDir(), t.TempDir()
	loader := NewLoaderWithOptions(user, project, false)
	path := filepath.Join(user, "settings.json")
	if err := os.WriteFile(path, []byte(`{"agents":{"explorer":null},"theme":"test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, load := range []func() (*Data, error){loader.Load, func() (*Data, error) { return loader.LoadFile(path) }} {
		settings, err := load()
		if settings != nil || err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "built-in role") {
			t.Fatalf("settings=%v, err=%v; want rejection with migration guidance", settings, err)
		}
	}
}
