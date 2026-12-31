// Deleting an account finds its settings by the form of their keys
// (account_settings.go). This test reads the source of every SetSetting call
// and fails on a key built any other way, which a deletion would leave behind.

package sqlstore

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The parts of a key only known when the server runs: an account's id, and
// anything else.
const (
	ownerPart = "{owner}"
	otherPart = "{?}"
)

var ownerKey = regexp.MustCompile(`^[a-z_]+:\{owner\}(:.*)?$`)

// reportKeys belong to a report, not to an account: reports are the server's and
// stay when an account goes. The rows hold a link's hash and a report's id.
var reportKeys = map[string]bool{"counter_link:{?}": true, "counter_notice:{?}": true}

func keyCovered(shape string) bool {
	return reportKeys[shape] || !strings.Contains(shape, "{") || (ownerKey.MatchString(shape) && settingAccount(shape) == ownerPart)
}

func TestEverySettingOfAnAccountIsDeletedWithIt(t *testing.T) {
	perAccount := map[string]bool{}
	for dir, files := range sourcePackages(t, "../../../..") {
		p := keyReader{files: files}
		for _, shape := range p.settingKeys() {
			if !keyCovered(shape) {
				t.Errorf("%s stores a setting under %q: write an account's key as \"name:<account id>\" or \"name:<account id>:more\", "+
					"so deleting the account deletes it", dir, shape)
			}
			if strings.Contains(shape, ownerPart) {
				perAccount[shape] = true
			}
		}
	}
	for _, known := range []string{"sync:{owner}:{?}", "file_sender_name:{owner}", "file_sender_ok:{owner}:{?}", "file_origin:{owner}:{?}",
		"file_opened:{owner}:{?}"} {
		if !perAccount[known] {
			t.Errorf("the source reader no longer finds %s; it found %v", known, perAccount)
		}
	}
}

// The reader sees through the ways a key is put together, and refuses the
// forms a deletion would miss.
func TestSettingKeysAreReadFromSource(t *testing.T) {
	const src = `package x
const server = "server_mode"
func good(owner kernel.OwnerID, id string) string { sum := hash(id); return "opened:" + string(owner) + ":" + sum }
func bare(owner kernel.OwnerID) string { return string(owner) + ":theme" }
func late(owner kernel.OwnerID, id string) string { return "seen:" + id + ":" + string(owner) }
func save(st S, key string) { st.SetSetting(ctx, key, "v") }
func f(st S, owner kernel.OwnerID, m Copy, id string) {
	st.SetSetting(ctx, server, "v")
	st.SetSetting(ctx, good(owner, id), "v")
	key := "name:" + string(m.Owner)
	st.SetSetting(ctx, key, "v")
	st.SetSetting(ctx, fmt.Sprintf("sync:%s:%s", owner, id), "v")
	save(st, "vapid")
	st.SetSetting(ctx, bare(owner), "v")
	st.SetSetting(ctx, late(owner, id), "v")
	st.SetSetting(ctx, "last_seen_" + string(owner), "v")
	save(st, "hidden:" + id)
}`
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"server_mode": true, "opened:{owner}:{?}": true, "name:{owner}": true, "sync:{owner}:{?}": true, "vapid": true,
		"{owner}:theme": false, "seen:{?}:{owner}": false, "last_seen_{owner}": false, "hidden:{?}": false}
	p := keyReader{files: []*ast.File{f}}
	got := p.settingKeys()
	if len(got) != len(want) {
		t.Errorf("read %q", got)
	}
	for _, shape := range got {
		if covered, ok := want[shape]; !ok || covered != keyCovered(shape) {
			t.Errorf("%s: covered %v, expected key %v", shape, keyCovered(shape), ok)
		}
	}
}

// sourcePackages parses the server's Go files by folder, without tests and
// the store suite.
func sourcePackages(t *testing.T, root string) map[string][]*ast.File {
	t.Helper()
	out := map[string][]*ast.File{}
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && d.Name() == "storetest" {
				return filepath.SkipDir
			}
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			out[filepath.Dir(path)] = append(out[filepath.Dir(path)], f)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// keyReader works out the settings keys one package writes.
type keyReader struct{ files []*ast.File }

// settingKeys are the shapes of the keys passed to SetSetting.
func (p keyReader) settingKeys() []string {
	var out []string
	p.eachCall("SetSetting", func(in *ast.FuncDecl, args []ast.Expr) {
		if len(args) == 3 { // ctx, key, value; the generated query takes two
			out = append(out, p.shapes(in, args[1])...)
		}
	})
	return out
}

// eachCall visits the calls of a function or method, and where they are.
func (p keyReader) eachCall(name string, visit func(in *ast.FuncDecl, args []ast.Expr)) {
	for _, f := range p.files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok && lastName(c.Fun) == name {
					visit(fn, c.Args)
				}
				return true
			})
		}
	}
}

// shapes are what key may be: one shape, or one for each caller when key is
// a parameter of the function.
func (p keyReader) shapes(in *ast.FuncDecl, key ast.Expr) []string {
	id, ok := key.(*ast.Ident)
	if i := paramIndex(in, id); ok && i >= 0 {
		var out []string
		p.eachCall(in.Name.Name, func(caller *ast.FuncDecl, args []ast.Expr) {
			out = append(out, p.shape(caller, args[i]))
		})
		return out
	}
	return []string{p.shape(in, key)}
}

func (p keyReader) shape(in *ast.FuncDecl, e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(x.Value); err == nil {
			return s
		}
	case *ast.BinaryExpr:
		return p.shape(in, x.X) + p.shape(in, x.Y)
	case *ast.SelectorExpr:
		if x.Sel.Name == "Owner" {
			return ownerPart
		}
	case *ast.Ident:
		return p.named(in, x)
	case *ast.CallExpr:
		return p.called(in, x)
	}
	return otherPart
}

// named is the shape of a parameter, a local variable or a constant.
func (p keyReader) named(in *ast.FuncDecl, id *ast.Ident) string {
	if paramIndex(in, id) >= 0 {
		if lastName(paramType(in, id)) == "OwnerID" {
			return ownerPart
		}
		return otherPart
	}
	shape := otherPart
	ast.Inspect(in, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && lastName(a.Lhs[0]) == id.Name {
			shape = p.shape(in, a.Rhs[0])
		}
		return true
	})
	for _, f := range p.files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				if v := s.(*ast.ValueSpec); v.Names[0].Name == id.Name && len(v.Values) == 1 {
					shape = p.shape(in, v.Values[0])
				}
			}
		}
	}
	return shape
}

// called is the shape of string(x), of fmt.Sprintf, or of what a function
// of the package returns last.
func (p keyReader) called(in *ast.FuncDecl, c *ast.CallExpr) string {
	switch lastName(c.Fun) {
	case "string":
		return p.shape(in, c.Args[0])
	case "Sprintf":
		out := p.shape(in, c.Args[0])
		for _, a := range c.Args[1:] {
			out = strings.Replace(out, "%s", p.shape(in, a), 1)
		}
		return strings.ReplaceAll(out, "%", otherPart)
	}
	for _, f := range p.files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || len(fn.Body.List) == 0 || fn.Recv != nil || fn.Name.Name != lastName(c.Fun) {
				continue
			}
			if r, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt); ok && len(r.Results) == 1 {
				return p.shape(fn, r.Results[0])
			}
		}
	}
	return otherPart
}

func lastName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	}
	return ""
}

func paramIndex(fn *ast.FuncDecl, id *ast.Ident) int {
	i := 0
	for _, f := range fn.Type.Params.List {
		for _, n := range f.Names {
			if id != nil && n.Name == id.Name {
				return i
			}
			i++
		}
	}
	return -1
}

func paramType(fn *ast.FuncDecl, id *ast.Ident) ast.Expr {
	for _, f := range fn.Type.Params.List {
		for _, n := range f.Names {
			if n.Name == id.Name {
				return f.Type
			}
		}
	}
	return nil
}
