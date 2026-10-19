package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	rustUseRe    = regexp.MustCompile(`^use\s+([a-zA-Z0-9_:]+)`)
	rustFnRe     = regexp.MustCompile(`^(?:pub(?:\(.*?\))?\s+)?(?:async\s+)?(?:unsafe\s+)?fn\s+([a-zA-Z0-9_]+)\s*(?:<.*?>)?\s*\((.*?)\)`)
	rustStructRe = regexp.MustCompile(`^(?:pub(?:\(.*?\))?\s+)?(?:struct|enum)\s+([a-zA-Z0-9_]+)`)
	rustTraitRe  = regexp.MustCompile(`^(?:pub(?:\(.*?\))?\s+)?trait\s+([a-zA-Z0-9_]+)`)
	rustImplRe   = regexp.MustCompile(`^impl(?:<.*?>)?\s+(?:([a-zA-Z0-9_]+)\s+for\s+)?([a-zA-Z0-9_]+)`)
	rustCallRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]+)\s*\(`)
	rustWordRe   = regexp.MustCompile(`\b([a-zA-Z0-9_]{2,})\b`)
)

type RustParser struct{}

func (p *RustParser) Parse(path string, content []byte) (*ParseResult, error) {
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

		// Use / Dependencies
		if m := rustUseRe.FindStringSubmatch(line); len(m) > 1 {
			target := strings.Trim(m[1], ";")
			result.Dependencies = append(result.Dependencies, target)
			result.References = append(result.References, Reference{
				SymbolName: target,
				Line:       lineNum,
				Context:    "import",
			})
		}

		// Impl blocks
		if m := rustImplRe.FindStringSubmatch(line); len(m) > 1 {
			target := m[2]
			if target == "" {
				target = m[1]
			}
			currentScope = target
		}

		// Structs / Enums
		if m := rustStructRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			kind := KindStruct
			if strings.Contains(line, "enum") {
				kind = KindType
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  strings.HasPrefix(line, "pub"),
			})
		} else if m := rustTraitRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindInterface,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  strings.HasPrefix(line, "pub"),
			})
		} else if m := rustFnRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			kind := KindFunction
			if currentScope != "" {
				kind = KindMethod
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(strings.TrimSuffix(line, "{"), ";"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  strings.HasPrefix(line, "pub"),
			})
		}

		// Calls
		callMatches := rustCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isRustKeyword(callee) {
				continue
			}
			caller := currentScope
			if caller == "" {
				caller = "<crate>"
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
		words := rustWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isRustKeyword(w) {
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

func isRustKeyword(w string) bool {
	switch w {
	case "as", "break", "const", "continue", "crate", "else", "enum", "extern",
		"false", "fn", "for", "if", "impl", "in", "let", "loop", "match", "mod",
		"move", "mut", "pub", "ref", "return", "self", "Self", "static", "struct",
		"super", "trait", "true", "type", "unsafe", "use", "where", "while",
		"async", "await", "dyn":
		return true
	default:
		return false
	}
}
