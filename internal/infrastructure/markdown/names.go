package markdown

import (
	"bytes"
	"regexp"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// atWord is an @ with the start of a name behind it, also written as a code. An
// @ inside a word or an address lights up nowhere.
var atWord = regexp.MustCompile(`(^|[^A-Za-z0-9])(@|&(?:commat|#0*64|#[xX]0*40);)[a-z0-9]`)

// behind is a bracket right behind another one, as in "[mai][ref]".
var behind = regexp.MustCompile(`\]\\?[\[(]`)

// namesOnly puts mention.Apart into every @word of running text that names
// nobody. A page with a name gets it into brackets that are no link too: the
// apps would read them as one, or as its address. It comes last, when links
// that are not allowed are words already.
type namesOnly struct{}

func (namesOnly) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	if !atWord.Match(src) {
		return
	}
	named := map[int]bool{}
	for _, m := range mention.Find(string(src)) {
		named[m.Start] = true
	}
	cut := map[int]bool{} // where Apart goes
	if len(named) > 0 {
		cut = insideBrackets(src)
	}
	var texts []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n.(type) {
		case *ast.CodeSpan, *ast.Link, *ast.AutoLink, *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.Text, *ast.String:
			if entering {
				texts = append(texts, n)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, n := range texts {
		switch n := n.(type) {
		case *ast.Text:
			from := n.Segment.Start
			for _, m := range atWord.FindAllSubmatchIndex(src[from:n.Segment.Stop], -1) {
				cut[from+m[5]] = !named[from+m[4]]
			}
			for at := from; at < n.Segment.Stop; at++ {
				if cut[at] {
					apart(n, ast.NewTextSegment(n.Segment.WithStop(at)))
					n.Segment = text.NewSegment(at, n.Segment.Stop)
				}
			}
		case *ast.String: // the words of a link or picture that is not allowed
			from := 0
			words := n.Value
			for _, m := range atWord.FindAllSubmatchIndex(words, -1) {
				apart(n, ast.NewString(words[from:m[5]]))
				from = m[5]
			}
			n.Value = words[from:]
		}
	}
}

// insideBrackets is where the words begin in brackets right behind others.
func insideBrackets(src []byte) map[int]bool {
	at := map[int]bool{}
	for _, m := range behind.FindAllIndex(src, -1) {
		// Behind a space, | or < the apps could take the rest for code, a table or HTML.
		at[m[1]] = m[1] < len(src) && !bytes.ContainsAny(src[m[1]:m[1]+1], " \t\r\n|<")
	}
	return at
}

// apart puts before, which ends with an @ or a bracket, in front of n and Apart between them.
func apart(n, before ast.Node) {
	mark := ast.NewString([]byte(mention.Apart))
	mark.SetCode(true) // written as it is
	n.Parent().InsertBefore(n.Parent(), n, before)
	n.Parent().InsertBefore(n.Parent(), n, mark)
}
