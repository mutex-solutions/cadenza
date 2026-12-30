package keywire_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Only the command on the agent's computer has a private key and opens an
// answer. Nothing of the server, or shared with it, does either.
func TestOnlyTheCommandCanOpenAnAnswer(t *testing.T) {
	const root = "../../../"
	opened := false
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(root+dir, func(path string, d fs.DirEntry, err error) error {
			rel := filepath.ToSlash(strings.TrimPrefix(path, root))
			if err != nil || d.IsDir() || !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") ||
				strings.HasPrefix(rel, "internal/pkg/keywire/") || strings.Contains(rel, "/storetest/") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			if !opensAnswers(file) {
				return nil
			}
			if strings.HasPrefix(rel, "internal/cli/") {
				opened = true
				return nil
			}
			t.Errorf("%s can open what a person sealed for a computer", rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !opened {
		t.Error("the command doesn't open answers any more: this test looks for the wrong thing")
	}
}

// opensAnswers says whether file uses HPKE itself, or keywire.Open.
func opensAnswers(file *ast.File) bool {
	name := ""
	for _, i := range file.Imports {
		switch strings.Trim(i.Path.Value, `"`) {
		case "crypto/hpke":
			return true
		case "github.com/mutex-solutions/cadenza/internal/pkg/keywire":
			name = "keywire"
			if i.Name != nil {
				name = i.Name.Name
			}
		}
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "Open" {
			x, ok := s.X.(*ast.Ident)
			found = found || ok && name != "" && x.Name == name
		}
		return !found
	})
	return found
}
