package indexer

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/boytegar/packboy-builder/internal/confdir"
)

var (
	defaultEngineMu sync.RWMutex
	defaultEngine   *Engine
)

// SetDefault sets the global default Engine.
func SetDefault(e *Engine) {
	defaultEngineMu.Lock()
	defer defaultEngineMu.Unlock()
	defaultEngine = e
}

// Default returns the global default Engine, or nil if not initialized.
func Default() *Engine {
	defaultEngineMu.RLock()
	defer defaultEngineMu.RUnlock()
	return defaultEngine
}

// Engine coordinates scanning, parsing, indexing, and querying the codebase.
type Engine struct {
	Root    string
	Storage *Storage
	Scanner *Scanner
	mu      sync.Mutex
}

// DefaultDBPath returns the standard path to .pcb/code_index.db.
func DefaultDBPath(root string) string {
	return filepath.Join(confdir.Dir(root), "code_index.db")
}

// IsIndexed checks if .pcb/code_index.db exists and is non-empty.
func IsIndexed(root string) bool {
	p := DefaultDBPath(root)
	fi, err := os.Stat(p)
	return err == nil && fi.Size() > 0
}

// HasIndex is an alias for IsIndexed.
func HasIndex(root string) bool {
	return IsIndexed(root)
}

// HasIndex returns whether this engine's root directory is indexed.
func (e *Engine) HasIndex() bool {
	return IsIndexed(e.Root)
}

// DeclinedMarkerPath returns the path to .pcb/.no_index.
func DeclinedMarkerPath(root string) string {
	return filepath.Join(confdir.Dir(root), ".no_index")
}

// declinedConfigFile returns the path to legacy .pcb/index_config.json.
func declinedConfigFile(root string) string {
	return filepath.Join(confdir.Dir(root), "index_config.json")
}

type IndexConfig struct {
	Declined  bool      `json:"declined"`
	UpdatedAt time.Time `json:"updated_at"`
}

// IsDeclined returns true if the user previously declined indexing for this workspace.
func IsDeclined(root string) bool {
	marker := DeclinedMarkerPath(root)
	if _, err := os.Stat(marker); err == nil {
		return true
	}
	cfgPath := declinedConfigFile(root)
	data, err := os.ReadFile(cfgPath)
	if err == nil {
		var cfg IndexConfig
		if err := json.Unmarshal(data, &cfg); err == nil && cfg.Declined {
			return true
		}
	}
	return false
}

// HasDeclined is an alias for IsDeclined.
func HasDeclined(root string) bool {
	return IsDeclined(root)
}

// HasDeclined returns whether indexing was declined for this engine's root directory.
func (e *Engine) HasDeclined() bool {
	return IsDeclined(e.Root)
}

// SetDeclined stores the user's decision to decline indexing for this workspace.
func SetDeclined(root string, val bool) error {
	marker := DeclinedMarkerPath(root)
	if val {
		if err := os.MkdirAll(filepath.Dir(marker), 0755); err != nil {
			return err
		}
		return os.WriteFile(marker, []byte("declined\n"), 0644)
	}
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// InitDefault initializes and registers the default Engine for root if indexed.
func InitDefault(root string) (*Engine, error) {
	if !IsIndexed(root) {
		return nil, nil
	}
	eng, err := NewEngine(root)
	if err != nil {
		return nil, err
	}
	SetDefault(eng)
	return eng, nil
}

// SyncFile updates the index for a file path (absolute or relative) asynchronously if default engine is set.
func SyncFile(path string) {
	eng := Default()
	if eng == nil {
		return
	}
	relPath := path
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(eng.Root, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			return
		}
		relPath = rel
	}
	go func() {
		_ = eng.IndexFile(context.Background(), relPath)
	}()
}

// NewEngine creates an Engine instance for the given root directory.
func NewEngine(root string) (*Engine, error) {
	dbPath := DefaultDBPath(root)
	storage, err := OpenStorage(dbPath)
	if err != nil {
		return nil, err
	}
	scanner := NewScanner(root)

	return &Engine{
		Root:    root,
		Storage: storage,
		Scanner: scanner,
	}, nil
}

// Close closes the underlying SQLite database.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Storage != nil {
		return e.Storage.Close()
	}
	return nil
}

// IndexAll scans all workspace files, updates changed files, and purges deleted files.
func (e *Engine) IndexAll(ctx context.Context, progress ProgressFunc) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	files, err := e.Scanner.Scan()
	if err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}

	trackedFiles, err := e.Storage.GetAllFiles(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch existing files: %w", err)
	}

	activeSet := make(map[string]bool)
	total := len(files)

	for i, relPath := range files {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if progress != nil {
			progress(i+1, total, relPath)
		}

		activeSet[relPath] = true
		fullPath := filepath.Join(e.Root, filepath.FromSlash(relPath))
		stat, err := os.Stat(fullPath)
		if err != nil {
			continue
		}

		hash, err := HashFile(fullPath)
		if err != nil {
			continue
		}

		// Skip unchanged file if hash and modtime match
		if existing, ok := trackedFiles[relPath]; ok {
			if existing.Hash == hash && existing.ModTime.Equal(stat.ModTime()) {
				continue
			}
		}

		content, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}

		parser := GetParser(relPath)
		if parser == nil {
			continue
		}

		parsed, err := parser.Parse(relPath, content)
		if err != nil {
			// Parsing failure on one file shouldn't halt the whole indexing
			continue
		}

		fi := FileInfo{
			Path:    relPath,
			Hash:    hash,
			ModTime: stat.ModTime(),
			Size:    stat.Size(),
		}

		if err := e.Storage.SaveFileIndex(ctx, fi, parsed); err != nil {
			return fmt.Errorf("failed to save index for %s: %w", relPath, err)
		}
	}

	// Purge deleted files
	for existingPath := range trackedFiles {
		if !activeSet[existingPath] {
			_ = e.Storage.DeleteFile(ctx, existingPath)
		}
	}

	_ = e.Storage.SetMeta(ctx, "last_index_time", time.Now().UTC().Format(time.RFC3339))
	_ = e.Storage.SetMeta(ctx, "indexed_files_count", fmt.Sprintf("%d", len(files)))

	return nil
}

// IndexFile re-indexes a single file if modified or added.
func (e *Engine) IndexFile(ctx context.Context, relPath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	relPath = filepath.ToSlash(relPath)
	if !IsSupportedFile(relPath) {
		return nil
	}

	fullPath := filepath.Join(e.Root, filepath.FromSlash(relPath))
	stat, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return e.Storage.DeleteFile(ctx, relPath)
		}
		return err
	}

	hash, err := HashFile(fullPath)
	if err != nil {
		return err
	}

	content, err := os.ReadFile(fullPath)
	if err != nil {
		return err
	}

	parser := GetParser(relPath)
	if parser == nil {
		return nil
	}

	parsed, err := parser.Parse(relPath, content)
	if err != nil {
		return err
	}

	fi := FileInfo{
		Path:    relPath,
		Hash:    hash,
		ModTime: stat.ModTime(),
		Size:    stat.Size(),
	}

	return e.Storage.SaveFileIndex(ctx, fi, parsed)
}

// DeleteFile removes a file from the index.
func (e *Engine) DeleteFile(ctx context.Context, relPath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.Storage.DeleteFile(ctx, filepath.ToSlash(relPath))
}

// SearchSymbols queries symbols by name, kind, pathPrefix.
func (e *Engine) SearchSymbols(ctx context.Context, query, kind, pathPrefix string, limit int) ([]Symbol, error) {
	return e.Storage.QuerySymbols(ctx, query, kind, pathPrefix, limit)
}

// FindUsages finds all references to a given symbol name.
func (e *Engine) FindUsages(ctx context.Context, symbolName string, limit int) ([]Reference, error) {
	return e.Storage.FindUsages(ctx, symbolName, limit)
}

// GetCallers finds who calls a function.
func (e *Engine) GetCallers(ctx context.Context, calleeName string, limit int) ([]Call, error) {
	return e.Storage.GetCallers(ctx, calleeName, limit)
}

// GetCallees finds what a function calls.
func (e *Engine) GetCallees(ctx context.Context, callerName string, limit int) ([]Call, error) {
	return e.Storage.GetCallees(ctx, callerName, limit)
}

// GetDependents finds files that import or depend on a target package/path.
func (e *Engine) GetDependents(ctx context.Context, target string, limit int) ([]Dependency, error) {
	return e.Storage.GetDependents(ctx, target, limit)
}

// SearchText searches files for raw text matching query.
func (e *Engine) SearchText(ctx context.Context, query string, maxResults int) ([]TextMatch, error) {
	if maxResults <= 0 || maxResults > 100 {
		maxResults = 50
	}

	files, err := e.Scanner.Scan()
	if err != nil {
		return nil, err
	}

	var matches []TextMatch
	for _, relPath := range files {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		fullPath := filepath.Join(e.Root, filepath.FromSlash(relPath))
		f, err := os.Open(fullPath)
		if err != nil {
			continue
		}

		scanner := bufio.NewScanner(f)
		lineNum := 0
		for scanner.Scan() {
			lineNum++
			line := scanner.Text()
			if strings.Contains(line, query) {
				matches = append(matches, TextMatch{
					FilePath:   relPath,
					LineNumber: lineNum,
					LineText:   strings.TrimSpace(line),
				})
				if len(matches) >= maxResults {
					f.Close()
					return matches, nil
				}
			}
		}
		f.Close()
	}

	return matches, nil
}
