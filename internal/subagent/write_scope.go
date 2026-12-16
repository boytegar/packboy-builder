package subagent

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/boytegar/packboy-builder/internal/setting"
	"github.com/boytegar/packboy-builder/internal/tool"
)

type writeScope struct {
	root  string
	cwd   string
	dir   *os.Root
	files map[string]bool
}

func newWriteScope(cwd string, paths []string) (*writeScope, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("edit requires write_paths with explicit workspace-relative files")
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	scope := &writeScope{root: root, cwd: abs, files: make(map[string]bool, len(paths))}
	for _, path := range paths {
		if !filepath.IsLocal(path) || path != filepath.Clean(path) || path == "." || strings.ContainsAny(path, "*?[]") {
			return nil, fmt.Errorf("invalid delegated file %q: write_paths must name explicit workspace-relative files with no wildcards or redundant path segments", path)
		}
		if err := scope.checkFile(path); err != nil {
			return nil, err
		}
		scope.files[path] = true
	}
	return scope, nil
}

// Require real directories and regular files. New files may be created in an
// existing directory; workers cannot create directory trees as a side effect.
func (s *writeScope) checkFile(path string) error {
	current := s.root
	parts := strings.Split(path, string(filepath.Separator))
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		last := i == len(parts)-1
		if last && os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("validate delegated file %q: %w", path, err)
		}
		if (last && !info.Mode().IsRegular()) || (!last && !info.IsDir()) {
			return fmt.Errorf("delegated file %q must not traverse links or target a non-regular file", path)
		}
	}
	return nil
}

func (s *writeScope) permittedFile(path string) bool {
	return s != nil && s.files[path] && s.checkFile(path) == nil &&
		setting.UnrecoverableReason(tool.ToolWrite, map[string]any{"file_path": filepath.Join(s.root, path)}) == ""
}

func (s *writeScope) mutationPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(s.cwd, abs)
	if err != nil || !s.permittedFile(rel) {
		return "", fmt.Errorf("write target is outside delegated write_paths: %s", path)
	}
	return rel, nil
}

// Replace the directory entry rather than writing through an existing inode.
// This prevents a delegated hard link from changing an undelegated file.
func (s *writeScope) WriteFile(path string, content []byte, mode os.FileMode) error {
	rel, err := s.mutationPath(path)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(rel), ".pcb-scoped-"+rand.Text())
	f, err := s.dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	defer s.dir.Remove(tmp)
	_, writeErr := f.Write(content)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return s.dir.Rename(tmp, rel)
}

func (s *writeScope) Remove(path string) error {
	rel, err := s.mutationPath(path)
	if err != nil {
		return err
	}
	return s.dir.Remove(rel)
}

func (s *writeScope) permit(name string, args map[string]any) (bool, string) {
	check := func(args map[string]any) bool {
		path, ok := args["file_path"].(string)
		return ok && s.permittedFile(path)
	}
	var key string
	switch name {
	case tool.ToolEdit, tool.ToolWrite:
		if check(args) {
			return true, ""
		}
	case tool.ToolMultiEdit:
		key = "edits"
	case tool.ToolMultiWrite:
		key = "files"
	}
	if key != "" {
		raw, ok := args[key].([]any)
		if ok && len(raw) > 0 {
			for _, item := range raw {
				fields, ok := item.(map[string]any)
				if !ok || !check(fields) {
					return false, "all write targets must be in delegated write_paths"
				}
			}
			return true, ""
		}
	}
	return false, "write target must be in delegated write_paths"
}

// fixedReadTool lists audited tools; shell and third-party tools cannot prove
// read-only behavior from their names or arguments alone.
func fixedReadTool(name string) bool {
	switch name {
	case tool.ToolRead, tool.ToolMultiRead, tool.ToolGrep, tool.ToolGlob,
		tool.ToolCodeGraph, tool.ToolLSP, tool.ToolGit, tool.ToolWebFetch, tool.ToolWebSearch,
		tool.ToolSkill, tool.ToolSendMessage:
		return true
	default:
		return false
	}
}

func fixedReadPermission(_ context.Context, name string, args map[string]any) (bool, string) {
	if fixedReadTool(name) {
		action, _ := args["action"].(string)
		if name == tool.ToolCodeGraph && action == "reindex" ||
			name == tool.ToolLSP && action == "restart" {
			return false, "action reserved for the parent"
		}
		if name == tool.ToolGit {
			target, _ := args["target"].(string)
			if strings.HasPrefix(target, "-") {
				return false, "Git target must be a ref or path, not an option"
			}
		}
		return true, ""
	}
	return false, "tool is outside the fixed subagent permission boundary"
}

func isScopedWriteTool(name string) bool {
	switch name {
	case tool.ToolEdit, tool.ToolWrite, tool.ToolMultiEdit, tool.ToolMultiWrite:
		return true
	default:
		return false
	}
}
