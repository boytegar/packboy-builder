package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/boytegar/packboy-builder/internal/atomicfile"
	"github.com/boytegar/packboy-builder/internal/graph/task"
)

const WorkspaceUsage = "Graph Engineering\n/graph ingest <file.json> · /graph stats · /graph query <id-or-alias> · /graph task <file.json>"
const maxGraphBytes = 8 << 20

type snapshot struct {
	Ontology *Ontology `json:"ontology,omitempty"`
	Nodes    []*Node   `json:"nodes"`
	Edges    []*Edge   `json:"edges"`
	Events   []*Event  `json:"events,omitempty"`
}

// RunWorkspace executes a local graph operation without agent or provider dependencies.
func RunWorkspace(cwd, args string) (string, error) {
	args = strings.TrimSpace(args)
	cmd, arg := args, ""
	if i := strings.IndexAny(args, " \t\n\r"); i >= 0 {
		cmd, arg = args[:i], strings.TrimSpace(args[i:])
	}
	if cmd == "" || cmd == "help" {
		return WorkspaceUsage, nil
	}
	if cwd == "" {
		return "", errors.New("workspace directory unavailable")
	}
	path := filepath.Join(cwd, ".pcb", "graph.json")
	switch cmd {
	case "ingest", "task":
		if arg == "" {
			return "", fmt.Errorf("usage: /graph %s <file.json>", cmd)
		}
		if !filepath.IsAbs(arg) {
			arg = filepath.Join(cwd, arg)
		}
		if cmd == "task" {
			return analyzeTaskFile(arg)
		}
		return ingestSnapshot(path, arg)
	case "stats", "query":
		if (cmd == "stats" && arg != "") || (cmd == "query" && arg == "") {
			return "", errors.New(WorkspaceUsage)
		}
		s, err := workspaceStore(path)
		if err != nil {
			return "", err
		}
		if cmd == "stats" {
			return graphStats(s), nil
		}
		return queryGraph(s, arg)
	default:
		return "", fmt.Errorf("unknown graph operation %q\n%s", cmd, WorkspaceUsage)
	}
}

func readGraphJSON(path string, dst any) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxGraphBytes {
		return fmt.Errorf("%q must be a regular JSON file no larger than %d bytes", path, maxGraphBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxGraphBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxGraphBytes {
		return fmt.Errorf("%q exceeds %d bytes", path, maxGraphBytes)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode %q: %w", path, err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%q must contain exactly one JSON value", path)
	}
	return nil
}

func workspaceStore(path string) (*Store, error) {
	s, err := NewStore("")
	if err != nil {
		return nil, err
	}
	var data *snapshot
	if err := readGraphJSON(path, &data); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := applySnapshot(s, data); err != nil {
		return nil, fmt.Errorf("invalid saved graph: %w", err)
	}
	return s, nil
}

func ingestSnapshot(path, source string) (string, error) {
	var data *snapshot
	if err := readGraphJSON(source, &data); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	lock := path + ".lock"
	if err := os.Mkdir(lock, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("graph import locked: %s (remove only if no import is running)", lock)
		}
		return "", err
	}
	defer os.Remove(lock)
	s, err := workspaceStore(path)
	if err != nil {
		return "", err
	}
	if err := applySnapshot(s, data); err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(snapshot{s.Ontology(), s.AllNodes(), s.AllEdges(), s.AllEvents()}, "", "  ")
	if err != nil {
		return "", err
	}
	if len(encoded) > maxGraphBytes {
		return "", fmt.Errorf("merged graph exceeds %d bytes", maxGraphBytes)
	}
	if err := atomicfile.Write(path, encoded, 0o600); err != nil {
		return "", err
	}
	return "Saved graph. " + graphStats(s), nil
}

func applySnapshot(s *Store, data *snapshot) error {
	if data == nil {
		return errors.New("expected a graph JSON object")
	}
	if data.Ontology != nil {
		if old := s.Ontology(); old != nil && !sameJSON(old, data.Ontology) {
			return errors.New("ontology conflicts with saved graph")
		}
		if err := s.SetOntology(data.Ontology); err != nil {
			return err
		}
	}
	if s.Ontology() == nil {
		return errors.New("first graph import requires an ontology")
	}
	for _, n := range data.Nodes {
		if n == nil {
			return errors.New("null node")
		}
		if err := addFact("node", n.ID, n, s.GetNode, s.AddNode); err != nil {
			return err
		}
	}
	for _, e := range data.Edges {
		if e == nil {
			return errors.New("null edge")
		}
		if err := addFact("edge", e.ID, e, s.GetEdge, s.AddEdge); err != nil {
			return err
		}
	}
	for _, ev := range data.Events {
		if ev == nil {
			return errors.New("null event")
		}
		for _, arg := range ev.Arguments {
			n, ok := s.GetNode(arg.NodeID)
			if !ok || strings.TrimSpace(arg.Role) == "" || (arg.NodeType != "" && n.Type != arg.NodeType) {
				return fmt.Errorf("event %q has invalid argument %q for node %q", ev.ID, arg.Role, arg.NodeID)
			}
		}
		if err := addFact("event", ev.ID, ev, s.GetEvent, s.AddEvent); err != nil {
			return err
		}
	}
	return nil
}

func addFact[T any](kind, id string, fact *T, get func(string) (*T, bool), add func(*T) error) error {
	if old, ok := get(id); ok {
		if sameJSON(old, fact) {
			return nil
		}
		return fmt.Errorf("conflicting %s ID %q", kind, id)
	}
	return add(fact)
}

func sameJSON[T any](a, b *T) bool {
	x, ex := json.Marshal(a)
	y, ey := json.Marshal(b)
	return ex == nil && ey == nil && string(x) == string(y)
}

func graphStats(s *Store) string {
	if s.Ontology() == nil {
		return "No graph yet. Use /graph ingest <file.json>."
	}
	return fmt.Sprintf("Graph %q: %d nodes, %d edges, %d events", s.Ontology().Name, len(s.AllNodes()), len(s.AllEdges()), len(s.AllEvents()))
}

func queryGraph(s *Store, term string) (string, error) {
	n, ok := s.GetNode(term)
	if !ok {
		for _, candidate := range s.AllNodes() {
			if candidate.HasAlias(term) {
				if n != nil {
					return "", fmt.Errorf("ambiguous alias %q; query by node ID", term)
				}
				n = candidate
			}
		}
	}
	if n == nil {
		return "", fmt.Errorf("node %q not found", term)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%q [%q] (%q) — source: %q", n.Label, n.Type, n.ID, n.Provenance.Source)
	for _, e := range s.AllEdges() {
		if e.Subject == n.ID || e.Object == n.ID {
			fmt.Fprintf(&b, "\n%q --%q--> %q — source: %q", e.Subject, e.Relation, e.Object, e.Provenance.Source)
		}
	}
	for _, ev := range s.AllEvents() {
		for _, arg := range ev.Arguments {
			if arg.NodeID == n.ID {
				fmt.Fprintf(&b, "\nEvent %q [%q] — source: %q", ev.ID, ev.Type, ev.Provenance.Source)
				break
			}
		}
	}
	return b.String(), nil
}

func analyzeTaskFile(path string) (string, error) {
	var data struct {
		Jobs []task.Job `json:"jobs"`
	}
	if err := readGraphJSON(path, &data); err != nil {
		return "", err
	}
	if len(data.Jobs) == 0 {
		return "", errors.New("task graph requires at least one job")
	}
	g := task.NewTaskGraph()
	for i := range data.Jobs {
		j := &data.Jobs[i]
		if strings.TrimSpace(j.ID) == "" || strings.TrimSpace(j.Name) == "" {
			return "", errors.New("task job requires non-blank ID and name")
		}
		if err := g.AddJob(j); err != nil {
			return "", err
		}
	}
	for _, j := range data.Jobs {
		seen := map[string]bool{}
		for _, dep := range j.Dependencies {
			if _, ok := g.GetJob(dep); !ok {
				return "", fmt.Errorf("job %q references unknown dependency %q", j.ID, dep)
			}
			if seen[dep] {
				return "", fmt.Errorf("job %q repeats dependency %q", j.ID, dep)
			}
			seen[dep] = true
		}
		if j.IsVerifier && (j.ID == j.VerifiesJob || !seen[j.VerifiesJob]) {
			return "", fmt.Errorf("verifier %q must depend on the job it verifies", j.ID)
		}
	}
	levels, err := g.ParallelLevels()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("Task graph analysis (no jobs executed)")
	for i, level := range levels {
		fmt.Fprintf(&b, "\nLevel %d: %s", i+1, strings.Join(displayIDs(level), ", "))
	}
	gates := g.HumanGates()
	ids := make([]string, 0, len(gates))
	for _, j := range gates {
		ids = append(ids, j.ID)
	}
	if len(ids) == 0 {
		ids = append(ids, "none")
	}
	fmt.Fprintf(&b, "\nHuman gates: %s", strings.Join(displayIDs(ids), ", "))
	return b.String(), nil
}

func displayIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id
		if strings.ContainsAny(id, " ,") || strings.ContainsFunc(id, func(r rune) bool { return r < ' ' || r > '~' }) {
			out[i] = fmt.Sprintf("%q", id)
		}
	}
	return out
}
