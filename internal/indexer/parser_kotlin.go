package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	ktFuncRe   = regexp.MustCompile(`^(?:(?:override|open|private|protected|public|internal|inline|suspend)\s+)*fun\s+(?:<.*?>\s+)?([a-zA-Z0-9_]+)\s*\((.*?)\)`)
	ktClassRe  = regexp.MustCompile(`^(?:(?:data|enum|sealed|open|abstract|internal|private)\s+)?(?:class|interface|object)\s+([a-zA-Z0-9_]+)`)
	ktImportRe = regexp.MustCompile(`^import\s+([a-zA-Z0-9_.*]+)`)
	ktCallRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]+)\s*\(`)
	ktWordRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]{2,})\b`)
)

type KotlinParser struct{}

func (p *KotlinParser) Parse(path string, content []byte) (*ParseResult, error) {
	result := &ParseResult{}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	lineNum := 0
	var currentScope string

	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") {
			continue
		}

		// Imports
		if m := ktImportRe.FindStringSubmatch(line); len(m) > 1 {
			target := m[1]
			result.Dependencies = append(result.Dependencies, target)
			result.References = append(result.References, Reference{
				SymbolName: target,
				Line:       lineNum,
				Context:    "import",
			})
		}

		// Classes / Interfaces / Objects
		if m := ktClassRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			currentScope = name
			kind := KindClass
			if strings.Contains(line, "interface") {
				kind = KindInterface
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  !strings.Contains(line, "private"),
			})
		} else if m := ktFuncRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			kind := KindFunction
			if currentScope != "" {
				kind = KindMethod
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  !strings.Contains(line, "private"),
			})
		}

		// Calls
		callMatches := ktCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isKotlinKeyword(callee) {
				continue
			}
			caller := currentScope
			if caller == "" {
				caller = "<file>"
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
		words := ktWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isKotlinKeyword(w) {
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

func isKotlinKeyword(w string) bool {
	switch w {
	case "package", "import", "class", "interface", "object", "fun", "val", "var",
		"if", "else", "when", "for", "while", "do", "return", "break", "continue",
		"throw", "try", "catch", "finally", "true", "false", "null", "this", "super",
		"is", "as", "in", "override", "private", "protected", "public", "internal",
		"open", "final", "abstract", "suspend", "inline":
		return true
	default:
		return false
	}
}
