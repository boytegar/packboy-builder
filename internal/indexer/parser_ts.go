package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	tsFuncDeclRe  = regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\s+([a-zA-Z0-9_$]+)\s*\((.*?)\)`)
	tsConstFuncRe = regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+([a-zA-Z0-9_$]+)\s*=\s*(?:async\s*)?\((.*?)\)\s*(?::\s*[^=]+)?\s*=>`)
	tsClassRe     = regexp.MustCompile(`^(?:export\s+)?(?:abstract\s+)?class\s+([a-zA-Z0-9_$]+)(?:\s+extends\s+([a-zA-Z0-9_$]+))?`)
	tsInterfaceRe = regexp.MustCompile(`^(?:export\s+)?interface\s+([a-zA-Z0-9_$]+)`)
	tsTypeRe      = regexp.MustCompile(`^(?:export\s+)?type\s+([a-zA-Z0-9_$]+)\s*=`)
	tsImportRe    = regexp.MustCompile(`import\s+.*?\s+from\s+['"]([^'"]+)['"]`)
	tsRequireRe   = regexp.MustCompile(`require\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	tsCallRe      = regexp.MustCompile(`\b([a-zA-Z0-9_$]+)\s*\(`)
	tsWordRe      = regexp.MustCompile(`\b([a-zA-Z0-9_$]{2,})\b`)
)

type TSJSParser struct{}

func (p *TSJSParser) Parse(path string, content []byte) (*ParseResult, error) {
	result := &ParseResult{}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	lineNum := 0
	var currentScope string

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") {
			continue
		}

		// Imports
		if m := tsImportRe.FindStringSubmatch(line); len(m) > 1 {
			result.Dependencies = append(result.Dependencies, m[1])
			result.References = append(result.References, Reference{
				SymbolName: m[1],
				Line:       lineNum,
				Context:    "import",
			})
		}
		if m := tsRequireRe.FindStringSubmatch(line); len(m) > 1 {
			result.Dependencies = append(result.Dependencies, m[1])
			result.References = append(result.References, Reference{
				SymbolName: m[1],
				Line:       lineNum,
				Context:    "import",
			})
		}

		// Function declarations
		if m := tsFuncDeclRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			exported := strings.HasPrefix(line, "export")
			sig := strings.TrimSuffix(line, "{")
			sig = strings.TrimSpace(sig)
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindFunction,
				Signature: sig,
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		} else if m := tsConstFuncRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			exported := strings.HasPrefix(line, "export")
			sig := strings.TrimSuffix(line, "{")
			sig = strings.TrimSpace(sig)
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindFunction,
				Signature: sig,
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		} else if m := tsClassRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			exported := strings.HasPrefix(line, "export")
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindClass,
				Signature: line,
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		} else if m := tsInterfaceRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			exported := strings.HasPrefix(line, "export")
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindInterface,
				Signature: line,
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		} else if m := tsTypeRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			exported := strings.HasPrefix(line, "export")
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindType,
				Signature: line,
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		}

		// Calls
		callMatches := tsCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isJSKeyword(callee) {
				continue
			}
			caller := currentScope
			if caller == "" {
				caller = "<module>"
			}
			result.Calls = append(result.Calls, Call{
				CallerName: caller,
				CalleeName: callee,
				Line:       lineNum,
			})
			result.References = append(result.References, Reference{
				SymbolName: callee,
				Line:       lineNum,
				Context:    "call",
			})
		}

		// Words / Identifiers
		words := tsWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isJSKeyword(w) {
				result.References = append(result.References, Reference{
					SymbolName: w,
					Line:       lineNum,
					Context:    "usage",
				})
			}
		}
	}

	return result, nil
}

func isJSKeyword(w string) bool {
	switch w {
	case "if", "for", "while", "do", "switch", "case", "catch", "return", "function",
		"const", "let", "var", "class", "interface", "type", "import", "export",
		"from", "default", "true", "false", "null", "undefined", "new", "this",
		"super", "extends", "implements", "async", "await", "typeof", "instanceof":
		return true
	default:
		return false
	}
}
