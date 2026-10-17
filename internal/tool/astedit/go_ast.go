package astedit

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strings"
)

var metaVarRe = regexp.MustCompile(`\$([a-zA-Z0-9_]+)`)

func toValidGoMeta(s string) string {
	return metaVarRe.ReplaceAllString(s, "__meta_$1")
}

func fromValidGoMeta(s string) string {
	re := regexp.MustCompile(`__meta_([a-zA-Z0-9_]+)`)
	return re.ReplaceAllString(s, "$$$1")
}

type replacementSpan struct {
	start int
	end   int
	text  string
}

// RewriteGoFile performs structural AST-aware replacement on a Go source file.
func RewriteGoFile(filePath string, pattern, rewrite string) (string, error) {
	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	src := string(contentBytes)

	trimmedPattern := strings.TrimSpace(pattern)
	trimmedRewrite := strings.TrimSpace(rewrite)

	// Check if this is a function declaration rewrite
	if strings.HasPrefix(trimmedPattern, "func ") {
		updated, ok, err := rewriteFuncDecl(src, trimmedPattern, trimmedRewrite)
		if err != nil {
			return "", err
		}
		if ok {
			formatted, fmtErr := format.Source([]byte(updated))
			if fmtErr == nil {
				return string(formatted), os.WriteFile(filePath, formatted, 0644)
			}
			return updated, os.WriteFile(filePath, []byte(updated), 0644)
		}
	}

	// Expression / statement matching
	updated, changed, err := rewriteExpression(src, pattern, rewrite)
	if err != nil {
		return "", err
	}
	if !changed {
		return "(no changes — pattern did not match AST)", nil
	}

	formatted, fmtErr := format.Source([]byte(updated))
	if fmtErr == nil {
		return string(formatted), os.WriteFile(filePath, formatted, 0644)
	}
	return updated, os.WriteFile(filePath, []byte(updated), 0644)
}

func extractFuncName(sig string) string {
	// e.g. "func Add(" or "func (r *R) Add("
	sig = strings.TrimPrefix(sig, "func")
	sig = strings.TrimSpace(sig)
	if strings.HasPrefix(sig, "(") {
		// Method receiver
		closeParen := strings.Index(sig, ")")
		if closeParen >= 0 {
			sig = strings.TrimSpace(sig[closeParen+1:])
		}
	}
	openParen := strings.Index(sig, "(")
	if openParen >= 0 {
		return strings.TrimSpace(sig[:openParen])
	}
	fields := strings.Fields(sig)
	if len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func rewriteFuncDecl(src, pattern, rewrite string) (string, bool, error) {
	targetName := extractFuncName(pattern)
	if targetName == "" {
		return src, false, fmt.Errorf("could not extract function name from pattern: %s", pattern)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return src, false, fmt.Errorf("failed to parse Go file: %w", err)
	}

	for _, decl := range file.Decls {
		fnDecl, ok := decl.(*ast.FuncDecl)
		if !ok || fnDecl.Name.Name != targetName {
			continue
		}

		startPos := fset.Position(fnDecl.Pos()).Offset
		endPos := fset.Position(fnDecl.End()).Offset

		if startPos < 0 || endPos > len(src) || startPos >= endPos {
			continue
		}

		// Replace function declaration
		newContent := src[:startPos] + rewrite + src[endPos:]
		return newContent, true, nil
	}

	return src, false, nil
}

func rewriteExpression(src, pattern, rewrite string) (string, bool, error) {
	patternGo := toValidGoMeta(pattern)
	patternExpr, err := parser.ParseExpr(patternGo)
	if err != nil {
		return src, false, fmt.Errorf("invalid pattern expression: %w", err)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return src, false, fmt.Errorf("failed to parse Go file: %w", err)
	}

	var spans []replacementSpan

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}

		bindings := make(map[string]string)
		if matchASTExpr(patternExpr, expr, src, fset, bindings) {
			startOffset := fset.Position(expr.Pos()).Offset
			endOffset := fset.Position(expr.End()).Offset
			if startOffset >= 0 && endOffset <= len(src) && startOffset < endOffset {
				replText := rewrite
				for k, v := range bindings {
					replText = strings.ReplaceAll(replText, "$"+k, v)
					replText = strings.ReplaceAll(replText, "__meta_"+k, v)
				}
				spans = append(spans, replacementSpan{
					start: startOffset,
					end:   endOffset,
					text:  replText,
				})
				return false // don't inspect children of matched node
			}
		}
		return true
	})

	if len(spans) == 0 {
		return src, false, nil
	}

	// Sort spans in descending order so earlier replacements don't shift later offsets
	sort.Slice(spans, func(i, j int) bool {
		return spans[i].start > spans[j].start
	})

	updated := src
	for _, span := range spans {
		updated = updated[:span.start] + span.text + updated[span.end:]
	}

	return updated, true, nil
}

func matchASTExpr(pat, target ast.Expr, src string, fset *token.FileSet, bindings map[string]string) bool {
	if pat == nil && target == nil {
		return true
	}
	if pat == nil || target == nil {
		return false
	}

	// If pattern is a meta variable identifier, e.g. __meta_X
	if patIdent, ok := pat.(*ast.Ident); ok && strings.HasPrefix(patIdent.Name, "__meta_") {
		varName := strings.TrimPrefix(patIdent.Name, "__meta_")
		nodeText := src[fset.Position(target.Pos()).Offset:fset.Position(target.End()).Offset]
		if existing, bound := bindings[varName]; bound {
			return existing == nodeText
		}
		bindings[varName] = nodeText
		return true
	}

	switch p := pat.(type) {
	case *ast.Ident:
		t, ok := target.(*ast.Ident)
		return ok && p.Name == t.Name

	case *ast.BasicLit:
		t, ok := target.(*ast.BasicLit)
		return ok && p.Value == t.Value

	case *ast.SelectorExpr:
		t, ok := target.(*ast.SelectorExpr)
		if !ok || p.Sel.Name != t.Sel.Name {
			return false
		}
		return matchASTExpr(p.X, t.X, src, fset, bindings)

	case *ast.CallExpr:
		t, ok := target.(*ast.CallExpr)
		if !ok {
			return false
		}
		if !matchASTExpr(p.Fun, t.Fun, src, fset, bindings) {
			return false
		}
		if len(p.Args) != len(t.Args) {
			return false
		}
		for i := range p.Args {
			if !matchASTExpr(p.Args[i], t.Args[i], src, fset, bindings) {
				return false
			}
		}
		return true

	case *ast.BinaryExpr:
		t, ok := target.(*ast.BinaryExpr)
		if !ok || p.Op != t.Op {
			return false
		}
		return matchASTExpr(p.X, t.X, src, fset, bindings) && matchASTExpr(p.Y, t.Y, src, fset, bindings)

	case *ast.UnaryExpr:
		t, ok := target.(*ast.UnaryExpr)
		if !ok || p.Op != t.Op {
			return false
		}
		return matchASTExpr(p.X, t.X, src, fset, bindings)

	case *ast.ParenExpr:
		t, ok := target.(*ast.ParenExpr)
		if !ok {
			return false
		}
		return matchASTExpr(p.X, t.X, src, fset, bindings)
	}

	var pBuf, tBuf bytes.Buffer
	_ = format.Node(&pBuf, fset, pat)
	_ = format.Node(&tBuf, fset, target)
	return pBuf.String() == tBuf.String()
}
