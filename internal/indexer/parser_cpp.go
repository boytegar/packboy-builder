package indexer

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	cppIncludeRe = regexp.MustCompile(`^#include\s+["<]([^">]+)[">]`)
	cppClassRe   = regexp.MustCompile(`^(?:class|struct)\s+([a-zA-Z0-9_]+)(?:\s*:\s*.*?)?(?:\s*\{|$)`)
	cppFuncRe    = regexp.MustCompile(`^(?:(?:inline|static|virtual|explicit|constexpr|friend)\s+)*(?:[a-zA-Z0-9_<>&*:]+\s+)+([a-zA-Z0-9_:]+)\s*\((.*?)\)(?:\s*(?:const|override|final|noexcept))*\s*(?:\{|;)`)
	cppCallRe    = regexp.MustCompile(`\b([a-zA-Z0-9_]+)\s*\(`)
	cppWordRe    = regexp.MustCompile(`\b([a-zA-Z0-9_]{2,})\b`)
)

type CPPParser struct{}

func (p *CPPParser) Parse(path string, content []byte) (*ParseResult, error) {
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

		// Includes
		if m := cppIncludeRe.FindStringSubmatch(line); len(m) > 1 {
			target := m[1]
			result.Dependencies = append(result.Dependencies, target)
			result.References = append(result.References, Reference{
				SymbolName: target,
				Line:       lineNum,
				Context:    "import",
			})
		}

		// Classes / Structs
		if m := cppClassRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			currentScope = name
			kind := KindClass
			if strings.HasPrefix(line, "struct") {
				kind = KindStruct
			}
			result.Symbols = append(result.Symbols, Symbol{
				Name:      name,
				Kind:      kind,
				Signature: strings.TrimSuffix(line, "{"),
				StartLine: lineNum,
				EndLine:   lineNum,
				Exported:  true,
			})
		} else if m := cppFuncRe.FindStringSubmatch(line); len(m) > 1 {
			name := m[1]
			if !isCPPKeyword(name) {
				kind := KindFunction
				if strings.Contains(name, "::") || currentScope != "" {
					kind = KindMethod
				}
				cleanName := name
				if idx := strings.LastIndex(name, "::"); idx >= 0 {
					cleanName = name[idx+2:]
				}
				result.Symbols = append(result.Symbols, Symbol{
					Name:      cleanName,
					Kind:      kind,
					Signature: strings.TrimSuffix(strings.TrimSuffix(line, "{"), ";"),
					StartLine: lineNum,
					EndLine:   lineNum,
					Exported:  true,
				})
			}
		}

		// Calls
		callMatches := cppCallRe.FindAllStringSubmatch(line, -1)
		for _, cm := range callMatches {
			callee := cm[1]
			if isCPPKeyword(callee) {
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
		words := cppWordRe.FindAllString(line, -1)
		for _, w := range words {
			if !isCPPKeyword(w) {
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

func isCPPKeyword(w string) bool {
	switch w {
	case "if", "else", "for", "while", "do", "switch", "case", "default", "return",
		"break", "continue", "goto", "typedef", "struct", "class", "union", "enum",
		"namespace", "using", "public", "protected", "private", "template", "typename",
		"const", "static", "volatile", "inline", "virtual", "explicit", "friend",
		"constexpr", "auto", "void", "int", "char", "float", "double", "bool",
		"true", "false", "nullptr", "sizeof", "new", "delete", "this", "throw",
		"try", "catch", "noexcept", "override", "final":
		return true
	default:
		return false
	}
}
