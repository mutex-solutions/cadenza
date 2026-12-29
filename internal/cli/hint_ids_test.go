package cli

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestHintsUseOnlyIdentifierWords(t *testing.T) {
	for _, id := range []string{"q_a; b", "p_`draft`", "pr_$(draft)", "r_'", "q_a\nb", "--help"} {
		var errOut bytes.Buffer
		a := App{Stderr: &errOut}
		a.warnResponseSave(id, errors.New("full"))
		for _, msg := range []string{
			waitNext(id),
			postNext(spec.ShowOutput{QuestionID: id, QuestionStatus: spec.QuestionAnswered}),
			postNext(spec.ShowOutput{QuestionID: "q_a", QuestionStatus: id}),
			questionsNext(spec.ShowOutput{QuestionIDs: []string{"q_a"}, PostID: id}),
			shareNext(spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: id}),
			replacedNext(id),
			lostFix("draw", map[string]string{"id": id}),
			fixOf(a.writeStart(spec.TemplateInfo{Name: id, Definition: []byte(`{}`)}, "a.html")),
			filesSaid(&spec.Response{ID: id, Files: []spec.ResponseFile{{}}}, " "),
			errOut.String(),
		} {
			if strings.Contains(msg, id) {
				t.Errorf("unexpected identifier in %q", msg)
			}
		}
	}
}

func fixOf(err error) string {
	var e *kernel.Error
	if errors.As(err, &e) {
		return e.Fix
	}
	return ""
}

func TestAWaitHintHasOnlyWordsOfItsOwn(t *testing.T) {
	dir := t.TempDir()
	a := &App{Getenv: func(k string) string { return map[string]string{"CADENZA_CONFIG_DIR": dir}[k] }}
	c := &client{a: a, server: "http://x", sess: agentSession{Agent: "aider", ID: "my $(notes)"}}
	if err := a.saveSessionKey(c.server, unnamedAgent, c.sess.ID, "k"); err != nil {
		t.Fatal(err)
	}
	refused := kernel.NotFound("no such question").WithFix("look again")
	if fix := fixOf(c.askedUnnamed(refused, "q_a")); !strings.Contains(fix, "`cadenza wait q_a --session 'my $(notes)'`") {
		t.Errorf("a session's id isn't one word: %q", fix)
	}
	if fix := fixOf(c.askedUnnamed(refused, "q_a; b")); fix != "look again" {
		t.Errorf("unexpected identifier in %q", fix)
	}
}

// ownWords are values in command hints that come from this computer or from
// the CLI itself, by function. A value from a server never belongs here.
var ownWords = map[string]string{
	"loadConfig": "target", "cmdLogin": "server", "loginLocal": "server keyFile", "cmdKey": "what",
	"writeStart": "word", "parseFlags": "command", "noArgs": "name", "unknownCommand": "near",
	"askedUnnamed": "session",
}

var (
	openCommand = regexp.MustCompile("`cadenza [^`]*$")
	formatVerb  = regexp.MustCompile(`%[a-z]`)
)

// commandValues are the values that n, a sum of texts or a call with a format,
// puts between the backticks of a command.
func commandValues(n ast.Node) (values []string) {
	text := ""
	add := func(v ast.Expr) {
		if openCommand.MatchString(text) {
			values = append(values, types.ExprString(v))
		}
		text += "…"
	}
	switch n := n.(type) {
	case *ast.BinaryExpr:
		for _, part := range summands(n) {
			if s, ok := literal(part); ok {
				text += s
			} else {
				add(part)
			}
		}
	case *ast.CallExpr:
		for i, arg := range n.Args {
			rest := n.Args[i+1:]
			for _, part := range summands(arg) {
				s, _ := literal(part)
				for j, piece := range formatVerb.Split(s, -1) {
					if j > 0 && len(rest) > 0 {
						add(rest[0])
						rest = rest[1:]
					}
					text += piece
				}
			}
			text = ""
		}
	}
	return values
}

func summands(e ast.Expr) []ast.Expr {
	if sum, ok := e.(*ast.BinaryExpr); ok && sum.Op == token.ADD {
		return append(summands(sum.X), summands(sum.Y)...)
	}
	return []ast.Expr{e}
}

func literal(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// Every value put into a `cadenza …` command is checked with hintID in the
// same function, quoted for the shell, or one of ownWords.
func TestEveryCommandHintChecksItsValues(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			checked := map[string]bool{}
			for _, word := range strings.Fields(ownWords[fn.Name.Name]) {
				checked[word] = true
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && types.ExprString(call.Fun) == "hintID" {
					checked[types.ExprString(call.Args[0])] = true
				}
				return true
			})
			ast.Inspect(fn, func(n ast.Node) bool {
				for _, s := range commandValues(n) {
					found++
					if !checked[s] && !strings.HasPrefix(s, "prepare.ShellQuote(") {
						t.Errorf("%s: %s puts %s into a command: check it with hintID", file.Name(), fn.Name.Name, s)
					}
				}
				return true
			})
		}
	}
	if found < 10 {
		t.Errorf("only %d values found in command hints", found)
	}
}
