package mention_test

import (
	"html"
	"math/rand/v2"
	"os"
	"regexp"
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
// wherever a name is found, never code, a link, an address or HTML, and the
// word a reader sees there ends where the name ends.
func FuzzOnlyRunningText(f *testing.F) {
	for _, r := range rows(f) {
		f.Add(r.Text)
	}
	f.Fuzz(func(t *testing.T, src string) {
		checkFound(t, src)
		if m := wrong(src); m != "" {
			t.Fatalf("%q: %s", src, m)
		}
	})
}

// pieces are what makes a parser take a text for something else.
var pieces = []string{
	"@mai", "@mai", "@mai", " @mai ", "\n", "\n", "\n", "\n\n", " ", " ", "  ", "    ", "\t", "`", "`", "``", "```", "````", "~~~", "> ", ">", "- ", "-", "* ",
	"1. ", "2) ", "[", "[", "]", "]", "](", "(", ")", "![", "[a]", "[a]: ", "[@mai]", ": ", "/u", "\"", "'", "<", ">", "<b>", "</b>", "<div>",
	"</div>", "<pre>", "</pre>", "<script>", "<!--", "-->", "<?", "?>", "<!A", "<a b=", "<a b=\"", "/>", "<https://a.b/", "https://a.b/", "www.a.b/", "|",
	"|", "|-|", "\n|-|-|\n", "---", "===", "# ", "\\", "*", "**", "_", "__", "~~", "a", "x y", "\r\n", "\u00a0", "é", "=", ";", "@", "0", "-", "!", "&amp;", ".", ",",
	"i", "<span>", "</span>", "<br>", "&#105;", "[i](/u)", "![i](/u)", "`h`", "<!-- n -->",
}

// TestMixedMarks holds texts of random pieces to the same rule as the fuzz
// test, the same ones each time.
func TestMixedMarks(t *testing.T) {
	randomTexts(t, rand.NewPCG(1, 2), pieces, 16, wrong)
}

// randomTexts are made of up to most+1 pieces. check says what is wrong with
// one; it is reported as the shortest text that still fails.
func randomTexts(t *testing.T, seed *rand.PCG, pieces []string, most int, check func(string) string) {
	t.Helper()
	rnd := rand.New(seed) //nolint:gosec // the same texts each time
	texts, _ := strconv.Atoi(os.Getenv("MENTION_TEXTS"))
	failed := map[string]bool{}
	for range max(texts, 20_000) {
		parts := make([]string, 2+rnd.IntN(most))
		for i := range parts {
			parts[i] = pieces[rnd.IntN(len(pieces))]
		}
		if check(strings.Join(parts, "")) == "" {
			continue
		}
		for i := 0; i < len(parts); i++ {
			less := slices.Delete(slices.Clone(parts), i, i+1)
			if check(strings.Join(less, "")) != "" {
				parts, i = less, -1
			}
		}
		if src := strings.Join(parts, ""); !failed[src] {
			failed[src] = true
			t.Errorf("%q: %s", src, check(src))
		}
		if len(failed) == 60 {
			return
		}
	}
}

// server reads Markdown as the server does (internal/infrastructure/markdown).
var server = goldmark.New(goldmark.WithExtensions(extension.Linkify, extension.TaskList, extension.Table, extension.Strikethrough))

// wrong says what is wrong with a name found in src: the server's parser sees
// no running text there, or a word that goes on after it.
func wrong(src string) string {
	found := mention.Find(src)
	if len(found) == 0 {
		return ""
	}
	doc := server.Parser().Parse(text.NewReader([]byte(src)))
	running := runningText(doc, src)
	for _, m := range found {
		if slices.Contains(running[m.Start:m.End], false) {
			return "@" + m.Handle + " is not running text"
		}
		if after := seenAfter(doc, src, m.End); goesOn.MatchString(after) {
			return "the word goes on after @" + m.Handle + ": " + strconv.Quote(after)
		}
	}
	return ""
}

// goesOn: marks between two parts belong to the word, at its end they may not.
var goesOn = regexp.MustCompile(`^[-._]*[\pL\pN]`)

// seenAfter is what a reader sees behind src[:end] in the same paragraph, cell
// or heading. Tags aren't seen, but <br> ends a line. A picture may be drawn as its words.
func seenAfter(doc ast.Node, src string, end int) string {
	var out strings.Builder
	inside := false
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if n.Type() != ast.TypeInline {
			if inside {
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		}
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Text:
			from := n.Segment.Start
			if from < end && end <= n.Segment.Stop {
				inside, from = true, end
			}
			if inside {
				out.WriteString(html.UnescapeString(strings.ToValidUTF8(src[from:n.Segment.Stop], "\ufffd")))
				if n.SoftLineBreak() || n.HardLineBreak() {
					out.WriteByte('\n')
				}
			}
		case *ast.RawHTML:
			if inside && strings.HasPrefix(string(n.Segments.Value([]byte(src))), "<br") {
				out.WriteByte('\n')
			}
		case *ast.AutoLink:
			if inside {
				out.Write(n.Label([]byte(src)))
			}
		}
		return ast.WalkContinue, nil
	})
	return out.String()
}

// runningText marks the bytes of src that are drawn as plain words.
func runningText(doc ast.Node, src string) []bool {
	out := make([]bool, len(src))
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
