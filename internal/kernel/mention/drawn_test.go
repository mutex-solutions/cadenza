package mention_test

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// layout is what puts a name in a list, a quote, a table, a heading or code.
var layout = []string{
	"@mai", "@mai", "@mai ", " @mai", "@mai\n", "@mai\n", "a", "a ", "a\n", "\n", "\n", "\n\n", "\r\n", " ", " ", "  ", "   ", "    ", "\t",
	"- ", "-", "* ", "*\n", "+ ", "+\n", "1. ", "1.\n", "2) ", "> ", ">", "# ", "---\n", "===\n", "\n```\n", "~~~\n", "|", "|", "||", "|-|\n", "\n-|-\n", ":-:|-\n",
}

// drawn is where the words @mai begin that the page shows as words of their
// own in running text.
func drawn(src string) []int {
	doc := server.Parser().Parse(text.NewReader([]byte(src)))
	running := runningText(doc, src)
	starts := map[int]bool{} // where a paragraph, heading or cell begins
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*ast.Text); ok && entering && t.PreviousSibling() == nil {
			starts[t.Segment.Start] = true
		}
		return ast.WalkContinue, nil
	})
	var out []int
	for at := 0; ; at++ {
		n := strings.Index(src[at:], "@mai")
		if n < 0 {
			return out
		}
		at += n
		end := at + len("@mai")
		if (starts[at] || strings.IndexByte(" \t\n", src[max(at, 1)-1]) >= 0) &&
			(end == len(src) || strings.IndexByte(" \t\r\n|", src[end]) >= 0) && !slices.Contains(running[at:end], false) {
			out = append(out, at)
		}
	}
}

// missed says which name on the page isn't found in src.
func missed(src string) string {
	found := map[int]bool{}
	for _, m := range mention.Find(src) {
		found[m.Start] = true
	}
	for _, at := range drawn(src) {
		if !found[at] {
			return "@mai at " + strconv.Itoa(at) + " is on the page and not found"
		}
	}
	return ""
}

// TestNamesOnThePageAreFound: a name the page shows as a word is found, and
// none that it shows as code, in random texts of lists, quotes and tables.
func TestNamesOnThePageAreFound(t *testing.T) {
	randomTexts(t, rand.NewPCG(3, 4), layout, 12, func(src string) string { return missed(src) + wrong(src) })
}
