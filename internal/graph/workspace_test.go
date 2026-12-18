package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceGraph(t *testing.T) {
	cwd := t.TempDir()
	input := filepath.Join(cwd, "input.json")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(input, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args string) string {
		t.Helper()
		got, err := RunWorkspace(cwd, args)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const prov = `"provenance":{"source":"notes.md","extracted_at":"2026-01-01T00:00:00Z","confidence":1}`
	write(`{"ontology":{"name":"work","entity_types":[{"name":"Person"}],"relations":[{"name":"KNOWS","domain":"Person","range":"Person"}]},"nodes":[{"id":"a","label":"Alice Smith","type":"Person",` + prov + `},{"id":"b","label":"Bob","type":"Person",` + prov + `}],"edges":[{"id":"a-b","subject":"a","object":"b","relation":"KNOWS",` + prov + `}]}`)
	run("ingest input.json")
	run("ingest input.json")
	if got := run("query Alice Smith"); !strings.Contains(got, "KNOWS") || !strings.Contains(got, "notes.md") {
		t.Fatal(got)
	}
	path := filepath.Join(cwd, ".pcb", "graph.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write(`{"nodes":[{"id":"a","label":"Conflicting Name","type":"Person",` + prov + `}]}`)
	if _, err = RunWorkspace(cwd, "ingest input.json"); err == nil {
		t.Fatal("accepted conflicting ID")
	}
	write(`{"edges":[{"id":"bad","subject":"a","object":"missing","relation":"KNOWS",` + prov + `}]}`)
	if _, err = RunWorkspace(cwd, "ingest input.json"); err == nil {
		t.Fatal("accepted missing endpoint")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("snapshot changed: %v", err)
	}
	write(`{"jobs":[{"id":"a","name":"Read"},{"id":"b","name":"Review","dependencies":["a"],"human_gate":true},{"id":"c","name":"Write","dependencies":["a"]}]}`)
	if got := run("task input.json"); !strings.Contains(got, "b, c") || !strings.Contains(got, "Human gates: b") {
		t.Fatal(got)
	}
	for _, dep := range []string{"missing", "b"} {
		write(`{"jobs":[{"id":"a","name":"A","dependencies":["` + dep + `"]},{"id":"b","name":"B","dependencies":["a"]}]}`)
		if _, err = RunWorkspace(cwd, "task input.json"); err == nil {
			t.Fatalf("accepted dependency %s", dep)
		}
	}
}
