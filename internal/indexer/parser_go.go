package indexer

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"strings"
)

// GoParser uses Go's standard AST parser to index Go files.
type GoParser struct{}

func (p *GoParser) Parse(path string, content []byte) (*ParseResult, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, content, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Go AST: %w", err)
	}

	result := &ParseResult{}

	// Extract imports
	for _, imp := range node.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)
		result.Dependencies = append(result.Dependencies, importPath)
		line := fset.Position(imp.Pos()).Line
		result.References = append(result.References, Reference{
			SymbolName: importPath,
			Line:       line,
			Context:    "import",
		})
	}

	// Track current function for call extraction
	var currentFunc string

	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			return true
		}

		switch x := n.(type) {
		case *ast.FuncDecl:
			sym := Symbol{
				Name:      x.Name.Name,
				StartLine: fset.Position(x.Pos()).Line,
				EndLine:   fset.Position(x.End()).Line,
				Exported:  x.Name.IsExported(),
			}

			if x.Recv != nil && len(x.Recv.List) > 0 {
				sym.Kind = KindMethod
				recvType := exprToString(fset, x.Recv.List[0].Type)
				sym.Signature = fmt.Sprintf("func (%s) %s%s", recvType, x.Name.Name, funcTypeToString(fset, x.Type))
				currentFunc = fmt.Sprintf("%s.%s", recvType, x.Name.Name)
			} else {
				sym.Kind = KindFunction
				sym.Signature = fmt.Sprintf("func %s%s", x.Name.Name, funcTypeToString(fset, x.Type))
				currentFunc = x.Name.Name
			}
			result.Symbols = append(result.Symbols, sym)

		case *ast.GenDecl:
			for _, spec := range x.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					sym := Symbol{
						Name:      s.Name.Name,
						StartLine: fset.Position(s.Pos()).Line,
						EndLine:   fset.Position(s.End()).Line,
						Exported:  s.Name.IsExported(),
					}
					switch s.Type.(type) {
					case *ast.StructType:
						sym.Kind = KindStruct
						sym.Signature = fmt.Sprintf("type %s struct", s.Name.Name)
					case *ast.InterfaceType:
						sym.Kind = KindInterface
						sym.Signature = fmt.Sprintf("type %s interface", s.Name.Name)
					default:
						sym.Kind = KindType
						sym.Signature = fmt.Sprintf("type %s %s", s.Name.Name, exprToString(fset, s.Type))
					}
					result.Symbols = append(result.Symbols, sym)

				case *ast.ValueSpec:
					for _, name := range s.Names {
						sym := Symbol{
							Name:      name.Name,
							StartLine: fset.Position(name.Pos()).Line,
							EndLine:   fset.Position(name.End()).Line,
							Exported:  name.IsExported(),
						}
						if x.Tok == token.CONST {
							sym.Kind = KindConstant
						} else {
							sym.Kind = KindVariable
						}
						if s.Type != nil {
							sym.Signature = fmt.Sprintf("%s %s %s", strings.ToLower(x.Tok.String()), name.Name, exprToString(fset, s.Type))
						} else {
							sym.Signature = fmt.Sprintf("%s %s", strings.ToLower(x.Tok.String()), name.Name)
						}
						result.Symbols = append(result.Symbols, sym)
					}
				}
			}

		case *ast.CallExpr:
			callee := exprToString(fset, x.Fun)
			line := fset.Position(x.Pos()).Line
			caller := currentFunc
			if caller == "" {
				caller = "<pkg>"
			}

			// Clean callee identifier (e.g. pkg.Func or Func)
			parts := strings.Split(callee, ".")
			leafName := parts[len(parts)-1]

			result.Calls = append(result.Calls, Call{
				CallerName: caller,
				CalleeName: leafName,
				Line:       line,
			})

			result.References = append(result.References, Reference{
				SymbolName: leafName,
				Line:       line,
				Context:    "call",
			})

		case *ast.Ident:
			// Record identifier reference if not a blank identifier or keyword
			if x.Name != "_" && len(x.Name) > 1 {
				line := fset.Position(x.Pos()).Line
				result.References = append(result.References, Reference{
					SymbolName: x.Name,
					Line:       line,
					Context:    "usage",
				})
			}
		}

		return true
	})

	return result, nil
}

func exprToString(fset *token.FileSet, expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, expr)
	return buf.String()
}

func funcTypeToString(fset *token.FileSet, fnType *ast.FuncType) string {
	if fnType == nil {
		return "()"
	}
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, fnType)
	s := buf.String()
	// printer prints "func(...)...", strip leading "func"
	return strings.TrimPrefix(s, "func")
}
