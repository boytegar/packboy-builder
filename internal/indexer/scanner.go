package indexer

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultSkipDirs lists directory names to always ignore during indexing.
var DefaultSkipDirs = map[string]bool{
	".git":         true,
	".pcb":         true,
	".idea":        true,
	".vscode":      true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"bin":          true,
	".cache":       true,
	"tmp":          true,
	"coverage":     true,
	"__pycache__":  true,
}

// Scanner scans files in a repository according to rules and ignore lists.
type Scanner struct {
	Root           string
	IgnorePatterns []string
}

// NewScanner creates a new Scanner for the given root directory.
func NewScanner(root string) *Scanner {
	s := &Scanner{Root: root}
	s.loadGitignore()
	return s
}

func (s *Scanner) loadGitignore() {
	giPath := filepath.Join(s.Root, ".gitignore")
	f, err := os.Open(giPath)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		s.IgnorePatterns = append(s.IgnorePatterns, line)
	}
}

// ShouldSkip checks if a relative file/directory path should be ignored.
func (s *Scanner) ShouldSkip(relPath string, isDir bool) bool {
	clean := filepath.ToSlash(relPath)
	parts := strings.Split(clean, "/")

	for _, p := range parts {
		if DefaultSkipDirs[p] {
			return true
		}
	}

	for _, pattern := range s.IgnorePatterns {
		pat := strings.TrimSuffix(pattern, "/")
		if strings.HasPrefix(pat, "/") {
			pat = strings.TrimPrefix(pat, "/")
			if matched, _ := filepath.Match(pat, clean); matched {
				return true
			}
		} else {
			// Match any component
			for _, p := range parts {
				if matched, _ := filepath.Match(pat, p); matched {
					return true
				}
			}
			if matched, _ := filepath.Match(pat, clean); matched {
				return true
			}
		}
	}

	return false
}

// Scan returns all supported relative file paths in the workspace.
func (s *Scanner) Scan() ([]string, error) {
	var files []string

	err := filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		rel, err := filepath.Rel(s.Root, path)
		if err != nil || rel == "." {
			return nil
		}

		isDir := d.IsDir()
		if s.ShouldSkip(rel, isDir) {
			if isDir {
				return filepath.SkipDir
			}
			return nil
		}

		if isDir {
			return nil
		}

		if !IsSupportedFile(rel) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		// Skip files larger than 1MB
		if info.Size() > 1024*1024 {
			return nil
		}

		files = append(files, filepath.ToSlash(rel))
		return nil
	})

	return files, err
}

// HashFile computes a SHA-256 hash of a file on disk.
func HashFile(fullPath string) (string, error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
