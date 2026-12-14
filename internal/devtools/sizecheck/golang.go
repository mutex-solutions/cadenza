package sizecheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
)

// goFuncs returns the declared functions and methods of a Go file. Function
// literals count toward the function that contains them.
func goFuncs(name string, src []byte) ([]fn, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	var out []fn
	for _, decl := range file.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if !ok || d.Body == nil {
			continue
		}
		out = append(out, fn{
			name:  goFuncName(d),
			start: fset.Position(d.Pos()).Line,
			end:   fset.Position(d.End()).Line,
			args:  countFields(d.Type.Params),
		})
	}
	return out, nil
}

// goFuncName returns Name, or Type.Name for a method.
func goFuncName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return d.Name.Name
	}
	return receiverType(d.Recv.List[0].Type) + "." + d.Name.Name
}

// receiverType strips pointers and type parameters from a receiver.
func receiverType(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return receiverType(t.X)
	case *ast.IndexExpr:
		return receiverType(t.X)
	case *ast.IndexListExpr:
		return receiverType(t.X)
	case *ast.Ident:
		return t.Name
	}
	return "?"
}

// countFields counts parameters: `a, b int` is two, an unnamed `int` is one.
func countFields(fl *ast.FieldList) int {
	if fl == nil {
		return 0
	}
	n := 0
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			n++
			continue
		}
		n += len(f.Names)
	}
	return n
}
