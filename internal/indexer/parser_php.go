package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	phpFuncRe      = regexp.MustCompile(`^(?:(?:public|protected|private|static|final|abstract)\s+)*function\s+([a-zA-Z0-9_]+)\s*\((.*?)\)`)
	phpClassRe     = regexp.MustCompile(`^(?:(?:final|abstract|readonly)\s+)?class\s+([a-zA-Z0-9_]+)`)
	phpInterfaceRe = regexp.MustCompile(`^interface\s+([a-zA-Z0-9_]+)`)
	phpTraitRe     = regexp.MustCompile(`^trait\s+([a-zA-Z0-9_]+)`)
	phpUseRe       = regexp.MustCompile(`^use\s+([\\a-zA-Z0-9_]+)`)
	phpCallRe      = regexp.MustCompile(`\b([a-zA-Z0-9_]+)\s*\(`)
	phpWordRe      = regexp.MustCompile(`\b([a-zA-Z0-9_]{2,})\b`)
)

type PHPParser struct{}

func (p *PHPParser) Parse(path string, content []byte) (*ParseResult, error) {
	result := &ParseResult{}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	lineNum := 0
	var currentScope string

	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") {
			continue
		}

		// Imports / Use
		if m := phpUseRe.FindStringSubmatch(line); len(m) > 1 {
			target := strings.Trim(m[1], ";")
			result.Dependencies = append(result.Dependencies, target)
			result.References = append(result.References, Reference{
				SymbolName: target,
				Line:       lineNum,
				Context:    "import",
			})
		}

		// Classes, Interfaces, Traits
		if m := phpClassRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindClass,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  true,
			})
		} else if m := phpInterfaceRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindInterface,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  true,
			})
		} else if m := phpTraitRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			currentScope = name
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      KindType,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  true,
			})
		} else if m := phpFuncRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			kind := KindFunction
			exported := true
			if strings.Contains(line, "private") {
				exported = false
			}
			if currentScope != "" {
				kind = KindMethod
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  exported,
			})
		}

		// Calls
		callMatches := phpCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isPHPKeyword(callee) {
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
		words := phpWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isPHPKeyword(w) {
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

func isPHPKeyword(w string) bool {
	switch w {
	case "function", "class", "interface", "trait", "public", "protected", "private",
		"static", "abstract", "final", "readonly", "echo", "print", "require",
		"require_once", "include", "include_once", "if", "else", "elseif", "while",
		"for", "foreach", "return", "switch", "case", "default", "break", "continue",
		"try", "catch", "finally", "throw", "new", "null", "true", "false", "array":
		return true
	default:
		return false
	}
}
