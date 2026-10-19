package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	pyDefRe    = regexp.MustCompile(`^(?:\s*)(?:async\s+)?def\s+([a-zA-Z0-9_]+)\s*\((.*?)\)`)
	pyClassRe  = regexp.MustCompile(`^(?:\s*)class\s+([a-zA-Z0-9_]+)(?:\((.*?)\))?\s*:`)
	pyImportRe = regexp.MustCompile(`^(?:from\s+([a-zA-Z0-9_.]+)\s+import|import\s+([a-zA-Z0-9_.,\s]+))`)
	pyCallRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]+)\s*\(`)
	pyWordRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]{2,})\b`)
)

type PythonParser struct{}

func (p *PythonParser) Parse(path string, content []byte) (*ParseResult, error) {
	result := &ParseResult{}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	lineNum := 0
	var currentFunc string

	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Imports
		if m := pyImportRe.FindStringSubmatch(line); len(m) > 0 {
			target := m[1]
			if target == "" && len(m) > 2 {
				target = m[2]
			}
			if target != "" {
				for _, part := range strings.Split(target, ",") {
					pkg := strings.TrimSpace(part)
					if pkg != "" {
						result.Dependencies = append(result.Dependencies, pkg)
						result.References = append(result.References, Reference{
							SymbolName: pkg,
							Line:       lineNum,
							Context:    "import",
						})
					}
				}
			}
		}

		// Functions / Methods
		if m := pyDefRe.FindStringSubmatch(raw); len(m) > 1 {
			name := m[1]
			kind := KindFunction
			if strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t") {
				kind = KindMethod
			}
			currentFunc = name
			exported := !strings.HasPrefix(name, "_")

			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSpace(line),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		} else if m := pyClassRe.FindStringSubmatch(raw); len(m) > 1 {
			name := m[1]
			currentFunc = name
			exported := !strings.HasPrefix(name, "_")

			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindClass,
				Signature: strings.TrimSpace(line),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		}

		// Calls
		callMatches := pyCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isPyKeyword(callee) {
				continue
			}
			caller := currentFunc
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

		// Identifiers
		words := pyWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isPyKeyword(w) {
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

func isPyKeyword(w string) bool {
	switch w {
	case "and", "as", "assert", "async", "await", "break", "class", "continue",
		"def", "del", "elif", "else", "except", "finally", "for", "from",
		"global", "if", "import", "in", "is", "lambda", "nonlocal", "not",
		"or", "pass", "raise", "return", "try", "while", "with", "yield",
		"True", "False", "None", "self", "cls":
		return true
	default:
		return false
	}
}
