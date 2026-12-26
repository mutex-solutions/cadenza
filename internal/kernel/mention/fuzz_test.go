package mention_test

import (
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// FuzzOnlyRunningText: the parser the server renders with sees running text
// wherever a name is found, never code, a link, an address or HTML.
func FuzzOnlyRunningText(f *testing.F) {
	for _, r := range rows(f) {
		f.Add(r.Text)
	}
	f.Fuzz(func(t *testing.T, src string) {
		checkFound(t, src)
		if m := wrong(src); m != "" {
			t.Fatalf("%q: @%s is not running text", src, m)
		}
	})
}

// pieces are what makes a parser take a text for something else.
var pieces = []string{
	"@mai", "@mai", "@mai", " @mai ", "\n", "\n", "\n", "\n\n", " ", " ", "  ", "    ", "\t", "`", "`", "``", "```", "````", "~~~", "> ", ">", "- ", "-", "* ",
	"1. ", "2) ", "[", "[", "]", "]", "](", "(", ")", "![", "[a]", "[a]: ", "[@mai]", ": ", "/u", "\"", "'", "<", ">", "<b>", "</b>", "<div>",
	"</div>", "<pre>", "</pre>", "<script>", "<!--", "-->", "<?", "?>", "<!A", "<a b=", "<a b=\"", "/>", "<https://a.b/", "https://a.b/", "www.a.b/", "|",
	"|", "|-|", "\n|-|-|\n", "---", "===", "# ", "\\", "*", "**", "_", "__", "~~", "a", "x y", "\r\n", "\u00a0", "é", "=", ";", "@", "0", "-", "!", "&amp;", ".", ",",
}

// TestMixedMarks holds texts of random pieces to the same rule as the fuzz
// test, the same ones each time.
func TestMixedMarks(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same texts each time
	texts, _ := strconv.Atoi(os.Getenv("MENTION_TEXTS"))
	failed := map[string]bool{}
	for range max(texts, 20_000) {
		parts := make([]string, 2+rnd.IntN(16))
		for i := range parts {
			parts[i] = pieces[rnd.IntN(len(pieces))]
		}
		if wrong(strings.Join(parts, "")) == "" {
			continue
		}
		for i := 0; i < len(parts); i++ { // the shortest text that still fails
			less := slices.Delete(slices.Clone(parts), i, i+1)
			if wrong(strings.Join(less, "")) != "" {
				parts, i = less, -1
			}
		}
		if src := strings.Join(parts, ""); !failed[src] {
			failed[src] = true
			t.Errorf("%q: @%s is not running text", src, wrong(src))
		}
		if len(failed) == 60 {
			return
		}
	}
}

// server reads Markdown as the server does (internal/infrastructure/markdown).
var server = goldmark.New(goldmark.WithExtensions(extension.Linkify, extension.TaskList, extension.Table, extension.Strikethrough))

// wrong is a name found in src where the server's parser sees no running text.
func wrong(src string) string {
	found := mention.Find(src)
	if len(found) == 0 {
		return ""
	}
	running := runningText(server, src)
	for _, m := range found {
		if slices.Contains(running[m.Start:m.End], false) {
			return m.Handle
		}
	}
	return ""
}

// runningText marks the bytes of src that are drawn as plain words.
func runningText(md goldmark.Markdown, src string) []bool {
	out := make([]bool, len(src))
	doc := md.Parser().Parse(text.NewReader([]byte(src)))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := n.(type) {
		case *ast.CodeSpan, *ast.Link, *ast.Image, *ast.AutoLink, *ast.RawHTML, *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			for i := n.Segment.Start; entering && i < n.Segment.Stop; i++ {
				out[i] = true
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}
