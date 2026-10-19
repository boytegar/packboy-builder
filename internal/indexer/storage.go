package indexer

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Storage handles persisting and querying code graph data in SQLite.
type Storage struct {
	db *sql.DB
}

// OpenStorage creates or opens a SQLite code index at the given path.
func OpenStorage(dbPath string) (*Storage, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	s := &Storage{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	return s, nil
}

// Close closes the underlying SQLite database.
func (s *Storage) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Storage) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT UNIQUE NOT NULL,
		hash TEXT NOT NULL,
		mod_time INTEGER NOT NULL,
		size INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS symbols (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		file_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		signature TEXT,
		start_line INTEGER NOT NULL,
		end_line INTEGER NOT NULL,
		exported INTEGER NOT NULL,
		FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS references_tbl (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		file_id INTEGER NOT NULL,
		symbol_name TEXT NOT NULL,
		line INTEGER NOT NULL,
		context TEXT NOT NULL,
		snippet TEXT,
		FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS calls (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		file_id INTEGER NOT NULL,
		caller_name TEXT NOT NULL,
		callee_name TEXT NOT NULL,
		line INTEGER NOT NULL,
		FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS dependencies (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		file_id INTEGER NOT NULL,
		import_path TEXT NOT NULL,
		FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS metadata (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_files_path ON files(path);
	CREATE INDEX IF NOT EXISTS idx_symbols_name ON symbols(name);
	CREATE INDEX IF NOT EXISTS idx_symbols_kind ON symbols(kind);
	CREATE INDEX IF NOT EXISTS idx_symbols_file ON symbols(file_id);
	CREATE INDEX IF NOT EXISTS idx_ref_symbol ON references_tbl(symbol_name);
	CREATE INDEX IF NOT EXISTS idx_ref_file ON references_tbl(file_id);
	CREATE INDEX IF NOT EXISTS idx_calls_caller ON calls(caller_name);
	CREATE INDEX IF NOT EXISTS idx_calls_callee ON calls(callee_name);
	CREATE INDEX IF NOT EXISTS idx_deps_import ON dependencies(import_path);
	`
	_, err := s.db.Exec(schema)
	return err
}

// GetFileInfo retrieves metadata for a single indexed path.
func (s *Storage) GetFileInfo(ctx context.Context, path string) (*FileInfo, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, path, hash, mod_time, size FROM files WHERE path = ?", path)
	var fi FileInfo
	var modUnix int64
	if err := row.Scan(&fi.ID, &fi.Path, &fi.Hash, &modUnix, &fi.Size); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	fi.ModTime = time.Unix(modUnix, 0)
	return &fi, nil
}

// GetAllFiles returns all tracked files in the database.
func (s *Storage) GetAllFiles(ctx context.Context) (map[string]FileInfo, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, path, hash, mod_time, size FROM files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]FileInfo)
	for rows.Next() {
		var fi FileInfo
		var modUnix int64
		if err := rows.Scan(&fi.ID, &fi.Path, &fi.Hash, &modUnix, &fi.Size); err != nil {
			return nil, err
		}
		fi.ModTime = time.Unix(modUnix, 0)
		res[fi.Path] = fi
	}
	return res, rows.Err()
}

// DeleteFile removes a file and cascades to its symbols, references, calls, and dependencies.
func (s *Storage) DeleteFile(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM files WHERE path = ?", path)
	return err
}

// SaveFileIndex writes or updates all parse data for a file in a single transaction.
func (s *Storage) SaveFileIndex(ctx context.Context, fi FileInfo, parsed *ParseResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete existing file entry if any
	_, err = tx.ExecContext(ctx, "DELETE FROM files WHERE path = ?", fi.Path)
	if err != nil {
		return err
	}

	// Insert file record
	res, err := tx.ExecContext(ctx,
		"INSERT INTO files (path, hash, mod_time, size) VALUES (?, ?, ?, ?)",
		fi.Path, fi.Hash, fi.ModTime.Unix(), fi.Size,
	)
	if err != nil {
		return err
	}
	fileID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	// Insert symbols
	if len(parsed.Symbols) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			"INSERT INTO symbols (file_id, name, kind, signature, start_line, end_line, exported) VALUES (?, ?, ?, ?, ?, ?, ?)",
		)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, sym := range parsed.Symbols {
			expInt := 0
			if sym.Exported {
				expInt = 1
			}
			if _, err := stmt.ExecContext(ctx, fileID, sym.Name, string(sym.Kind), sym.Signature, sym.StartLine, sym.EndLine, expInt); err != nil {
				return err
			}
		}
	}

	// Insert references
	if len(parsed.References) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			"INSERT INTO references_tbl (file_id, symbol_name, line, context, snippet) VALUES (?, ?, ?, ?, ?)",
		)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, ref := range parsed.References {
			if _, err := stmt.ExecContext(ctx, fileID, ref.SymbolName, ref.Line, ref.Context, ref.Snippet); err != nil {
				return err
			}
		}
	}

	// Insert calls
	if len(parsed.Calls) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			"INSERT INTO calls (file_id, caller_name, callee_name, line) VALUES (?, ?, ?, ?)",
		)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, call := range parsed.Calls {
			if _, err := stmt.ExecContext(ctx, fileID, call.CallerName, call.CalleeName, call.Line); err != nil {
				return err
			}
		}
	}

	// Insert dependencies
	if len(parsed.Dependencies) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			"INSERT INTO dependencies (file_id, import_path) VALUES (?, ?)",
		)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, dep := range parsed.Dependencies {
			if _, err := stmt.ExecContext(ctx, fileID, dep); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// QuerySymbols searches symbols by name query, kind, path prefix.
func (s *Storage) QuerySymbols(ctx context.Context, query, kind, pathPrefix string, limit int) ([]Symbol, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var sb strings.Builder
	sb.WriteString(`
		SELECT s.id, s.file_id, f.path, s.name, s.kind, s.signature, s.start_line, s.end_line, s.exported
		FROM symbols s
		JOIN files f ON s.file_id = f.id
		WHERE 1=1
	`)
	var args []any

	if query != "" {
		sb.WriteString(" AND s.name LIKE ?")
		args = append(args, "%"+query+"%")
	}
	if kind != "" {
		sb.WriteString(" AND s.kind = ?")
		args = append(args, kind)
	}
	if pathPrefix != "" {
		sb.WriteString(" AND f.path LIKE ?")
		args = append(args, pathPrefix+"%")
	}

	sb.WriteString(" ORDER BY s.name ASC LIMIT ?")
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []Symbol
	for rows.Next() {
		var sym Symbol
		var kindStr string
		var expInt int
		if err := rows.Scan(&sym.ID, &sym.FileID, &sym.FilePath, &sym.Name, &kindStr, &sym.Signature, &sym.StartLine, &sym.EndLine, &expInt); err != nil {
			return nil, err
		}
		sym.Kind = SymbolKind(kindStr)
		sym.Exported = (expInt == 1)
		res = append(res, sym)
	}
	return res, rows.Err()
}

// FindUsages finds all references to a given symbol name.
func (s *Storage) FindUsages(ctx context.Context, symbolName string, limit int) ([]Reference, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.file_id, f.path, r.symbol_name, r.line, r.context, COALESCE(r.snippet, '')
		FROM references_tbl r
		JOIN files f ON r.file_id = f.id
		WHERE r.symbol_name = ?
		ORDER BY f.path ASC, r.line ASC
		LIMIT ?
	`, symbolName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []Reference
	for rows.Next() {
		var ref Reference
		if err := rows.Scan(&ref.ID, &ref.FileID, &ref.FilePath, &ref.SymbolName, &ref.Line, &ref.Context, &ref.Snippet); err != nil {
			return nil, err
		}
		res = append(res, ref)
	}
	return res, rows.Err()
}

// GetCallers finds all functions/methods that call calleeName.
func (s *Storage) GetCallers(ctx context.Context, calleeName string, limit int) ([]Call, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.file_id, f.path, c.caller_name, c.callee_name, c.line
		FROM calls c
		JOIN files f ON c.file_id = f.id
		WHERE c.callee_name = ?
		ORDER BY f.path ASC, c.line ASC
		LIMIT ?
	`, calleeName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []Call
	for rows.Next() {
		var call Call
		if err := rows.Scan(&call.ID, &call.FileID, &call.FilePath, &call.CallerName, &call.CalleeName, &call.Line); err != nil {
			return nil, err
		}
		res = append(res, call)
	}
	return res, rows.Err()
}

// GetCallees finds all functions/methods called by callerName.
func (s *Storage) GetCallees(ctx context.Context, callerName string, limit int) ([]Call, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.file_id, f.path, c.caller_name, c.callee_name, c.line
		FROM calls c
		JOIN files f ON c.file_id = f.id
		WHERE c.caller_name = ?
		ORDER BY f.path ASC, c.line ASC
		LIMIT ?
	`, callerName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []Call
	for rows.Next() {
		var call Call
		if err := rows.Scan(&call.ID, &call.FileID, &call.FilePath, &call.CallerName, &call.CalleeName, &call.Line); err != nil {
			return nil, err
		}
		res = append(res, call)
	}
	return res, rows.Err()
}

// GetDependents finds which files import a given path or package name.
func (s *Storage) GetDependents(ctx context.Context, importTarget string, limit int) ([]Dependency, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.file_id, f.path, d.import_path
		FROM dependencies d
		JOIN files f ON d.file_id = f.id
		WHERE d.import_path LIKE ?
		ORDER BY f.path ASC
		LIMIT ?
	`, "%"+importTarget+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []Dependency
	for rows.Next() {
		var dep Dependency
		if err := rows.Scan(&dep.ID, &dep.FileID, &dep.FilePath, &dep.ImportPath); err != nil {
			return nil, err
		}
		res = append(res, dep)
	}
	return res, rows.Err()
}

// GetMeta reads a key from metadata table.
func (s *Storage) GetMeta(ctx context.Context, key string) (string, error) {
	var val string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key = ?", key).Scan(&val)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

// SetMeta writes a key-value pair to metadata table.
func (s *Storage) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO metadata (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		key, value,
	)
	return err
}

// Stats returns overall counts from the index.
func (s *Storage) Stats(ctx context.Context) (files int, symbols int, refs int, calls int, err error) {
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM files").Scan(&files)
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM symbols").Scan(&symbols)
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM references_tbl").Scan(&refs)
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM calls").Scan(&calls)
	return
}
