package indexer

import "time"

// SymbolKind represents the type of a code symbol.
type SymbolKind string

const (
	KindFunction  SymbolKind = "function"
	KindMethod    SymbolKind = "method"
	KindStruct    SymbolKind = "struct"
	KindInterface SymbolKind = "interface"
	KindClass     SymbolKind = "class"
	KindType      SymbolKind = "type"
	KindVariable  SymbolKind = "variable"
	KindConstant  SymbolKind = "constant"
)

// Symbol represents an extracted code symbol (function, class, struct, etc.).
type Symbol struct {
	ID        int64      `json:"id,omitempty"`
	FileID    int64      `json:"file_id,omitempty"`
	FilePath  string     `json:"file_path,omitempty"`
	Name      string     `json:"name"`
	Kind      SymbolKind `json:"kind"`
	Signature string     `json:"signature"`
	StartLine int        `json:"start_line"`
	EndLine   int        `json:"end_line"`
	Exported  bool       `json:"exported"`
}

// Reference represents a symbol reference or identifier occurrence in code.
type Reference struct {
	ID         int64  `json:"id,omitempty"`
	FileID     int64  `json:"file_id,omitempty"`
	FilePath   string `json:"file_path,omitempty"`
	SymbolName string `json:"symbol_name"`
	Line       int    `json:"line"`
	Context    string `json:"context"` // "call", "type", "import", "usage"
	Snippet    string `json:"snippet,omitempty"`
}

// Call represents a caller -> callee invocation edge in code.
type Call struct {
	ID         int64  `json:"id,omitempty"`
	CallerName string `json:"caller_name"`
	CalleeName string `json:"callee_name"`
	FileID     int64  `json:"file_id,omitempty"`
	FilePath   string `json:"file_path,omitempty"`
	Line       int    `json:"line"`
}

// Dependency represents an imported package or file path.
type Dependency struct {
	ID         int64  `json:"id,omitempty"`
	FileID     int64  `json:"file_id,omitempty"`
	FilePath   string `json:"file_path,omitempty"`
	ImportPath string `json:"import_path"`
}

// FileInfo holds metadata about an indexed file on disk.
type FileInfo struct {
	ID      int64     `json:"id,omitempty"`
	Path    string    `json:"path"`
	Hash    string    `json:"hash"`
	ModTime time.Time `json:"mod_time"`
	Size    int64     `json:"size"`
}

// ParseResult holds all extracted elements from parsing a single file.
type ParseResult struct {
	Symbols      []Symbol
	References   []Reference
	Calls        []Call
	Dependencies []string
}

// TextMatch holds a hit for full-text search.
type TextMatch struct {
	FilePath   string `json:"file_path"`
	LineNumber int    `json:"line_number"`
	LineText   string `json:"line_text"`
}

// ProgressFunc receives progress updates during indexing.
type ProgressFunc func(current, total int, currentFile string)
