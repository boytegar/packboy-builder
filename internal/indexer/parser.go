package indexer

import (
	"path/filepath"
	"strings"
)

// Parser extracts symbols, references, and dependencies from source code.
type Parser interface {
	Parse(path string, content []byte) (*ParseResult, error)
}

// GetParser returns the appropriate parser for a given file path.
func GetParser(path string) Parser {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return &GoParser{}
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		return &TSJSParser{}
	case ".py", ".pyw":
		return &PythonParser{}
	case ".php":
		return &PHPParser{}
	case ".kt", ".kts":
		return &KotlinParser{}
	case ".cpp", ".cc", ".cxx", ".c", ".hpp", ".h", ".hxx":
		return &CPPParser{}
	case ".rs":
		return &RustParser{}
	default:
		return nil
	}
}

// IsSupportedFile returns true if the file extension is supported for indexing.
func IsSupportedFile(path string) bool {
	return GetParser(path) != nil
}
