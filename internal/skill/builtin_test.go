package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetiredBuiltinGraphSkillIsNotLoaded(t *testing.T) {
	if _, err := builtinFS.Open("builtin/graph/SKILL.md"); !os.IsNotExist(err) {
		t.Fatalf("built-in graph skill still embedded: %v", err)
	}
	loader := newLoader(t.TempDir())
	skills, err := loader.loadAll()
	if err != nil {
		t.Fatal(err)
	}
	if sk := skills["graph"]; sk != nil && sk.Scope == ScopeBuiltin {
		t.Fatal("obsolete cached graph skill was loaded")
	}
}

func TestBuiltinSpecSkillLoads(t *testing.T) {
	root, err := materializeBuiltinSkills()
	if err != nil {
		t.Fatalf("materializeBuiltinSkills: %v", err)
	}
	if root == "" {
		t.Fatal("expected non-empty materialize root")
	}

	loader := newLoader(t.TempDir())
	skills, err := loader.loadAll()
	if err != nil {
		t.Fatalf("loadAll: %v", err)
	}

	sk, ok := skills["spec"]
	if !ok {
		t.Fatal("builtin spec skill missing from loadAll")
	}
	if sk.Scope != ScopeBuiltin {
		t.Fatalf("Scope = %s, want builtin", sk.Scope)
	}
	if sk.Name != "spec" {
		t.Fatalf("Name = %q, want spec", sk.Name)
	}
	if sk.ArgumentHint == "" {
		t.Fatal("ArgumentHint should be set for /spec usage")
	}
	if len(sk.References) == 0 {
		t.Fatal("spec skill should ship reference files")
	}

	body := sk.GetInstructions()
	for _, want := range []string{"Spec Generation", "Phase 1", "Phase 2", "context/"} {
		if !strings.Contains(body, want) {
			t.Fatalf("instructions missing %q (len=%d)", want, len(body))
		}
	}
}

func TestBuiltinCodeReviewSkillLoads(t *testing.T) {
	root, err := materializeBuiltinSkills()
	if err != nil {
		t.Fatalf("materializeBuiltinSkills: %v", err)
	}
	if root == "" {
		t.Fatal("expected non-empty materialize root")
	}

	loader := newLoader(t.TempDir())
	skills, err := loader.loadAll()
	if err != nil {
		t.Fatalf("loadAll: %v", err)
	}

	sk, ok := skills["code-review"]
	if !ok {
		t.Fatal("builtin code-review skill missing from loadAll")
	}
	if sk.Scope != ScopeBuiltin {
		t.Fatalf("Scope = %s, want builtin", sk.Scope)
	}
	if sk.Name != "code-review" {
		t.Fatalf("Name = %q, want code-review", sk.Name)
	}
	if sk.Origin != "builtin" {
		t.Fatalf("Origin = %q, want builtin", sk.Origin)
	}
	if sk.Description == "" {
		t.Fatal("Description should be set")
	}

	body := sk.GetInstructions()
	if len(body) < 4000 {
		t.Fatalf("instructions too short: %d bytes", len(body))
	}
	for _, want := range []string{
		"Phase 1", "Phase 5", "Phase 8",
		"file:line", "Race", "Security", "Performance",
		"N+1", "errors.Is", "errors.As",
		"correctness", "critical", "high", "medium",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("instructions missing %q (len=%d)", want, len(body))
		}
	}
}

func TestProjectSkillShadowsBuiltin(t *testing.T) {
	tmp := t.TempDir()
	skillDir := tmp + "/.pcb/skills/spec"
	if err := writeTestSkill(skillDir, "spec", "project override body"); err != nil {
		t.Fatal(err)
	}

	loader := newLoader(tmp)
	skills, err := loader.loadAll()
	if err != nil {
		t.Fatalf("loadAll: %v", err)
	}
	sk, ok := skills["spec"]
	if !ok {
		t.Fatal("spec skill missing")
	}
	if sk.Scope != ScopeProject {
		t.Fatalf("Scope = %s, want project (shadow builtin)", sk.Scope)
	}
	if got := sk.GetInstructions(); !strings.Contains(got, "project override body") {
		t.Fatalf("expected project body, got %q", got)
	}
}

func writeTestSkill(dir, name, body string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := "---\nname: " + name + "\ndescription: test\n---\n\n" + body + "\n"
	return os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644)
}
