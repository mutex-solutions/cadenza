package mcptools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Walk the actual fixes, not a second list of their wording. The CLI also
// has usage errors for parsing commands, which tools never invoke.
func TestToolFixes(t *testing.T) {
	fs := token.NewFileSet()
	for _, dir := range []string{".", "../adapters/mcphttp", "../usecase/*", "../domain/*", "../media", "../template", "../cli/prepare", "../cli"} {
		files, err := filepath.Glob(dir + "/*.go")
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fs, file, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range f.Decls {
				if dir == "../cli" && !toolCode(decl) {
					continue
				}
				for n := range ast.Preorder(decl) {
					fix := fixAt(n)
					if fix != "" {
						checkToolFix(t, fs.Position(n.Pos()), fix)
					}
				}
			}
		}
	}
}

func astName(e ast.Expr) string {
	if ptr, ok := e.(*ast.StarExpr); ok {
		e = ptr.X
	}
	if name, ok := e.(*ast.Ident); ok {
		return name.Name
	}
	return ""
}

func toolCode(decl ast.Decl) bool {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return false
	}
	if fn.Recv != nil && len(fn.Recv.List) > 0 && astName(fn.Recv.List[0].Type) == "localBackend" {
		return true
	}
	switch fn.Name.Name {
	case "buildShow", "showData", "canSetLanguage", "needQuestions", "olderForOwnNotes", "do", "loadConfig", "errConfigDamaged",
		"resolveSession", "askedUnnamed", "readData", "lostFix", "upload", "prepareFiles", "agentClient", "mint", "call",
		"waitAnswer", "waitAnswers", "responses", "saveNote", "definition":
		return true
	}
	return false
}

var commandInFix = regexp.MustCompile(`\bcadenza [a-z]`)

func checkToolFix(t *testing.T, at token.Position, fix string) {
	t.Helper()
	fix = strings.NewReplacer("%s", "q_1", "%d", "2").Replace(fix)
	got := errorText(kernel.Invalid("problem").WithFix("%s", fix))
	if strings.Contains(got, "--") || commandInFix.MatchString(got) {
		t.Errorf("%s: %s", at, got)
	}
}

func fixAt(n ast.Node) string {
	switch x := n.(type) {
	case *ast.CallExpr:
		sel, ok := x.Fun.(*ast.SelectorExpr)
		if !ok {
			return ""
		}
		if sel.Sel.Name == "WithFix" {
			return literalFix(x.Args[0])
		}
		if sel.Sel.Name == "add" && len(x.Args) == 2 {
			return literalFix(x.Args[1])
		}
	case *ast.ValueSpec:
		if len(x.Values) == 1 && strings.HasSuffix(x.Names[0].Name, "Fix") {
			return literalFix(x.Values[0])
		}
	case *ast.AssignStmt:
		if len(x.Lhs) == 1 && len(x.Rhs) == 1 {
			if name, ok := x.Lhs[0].(*ast.Ident); ok && name.Name == "fix" {
				return literalFix(x.Rhs[0])
			}
		}
	}
	return ""
}

func literalFix(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		s, _ := strconv.Unquote(v.Value)
		return s
	case *ast.BinaryExpr:
		if v.Op == token.ADD {
			return literalFix(v.X) + literalFix(v.Y)
		}
	}
	return "q_1"
}
