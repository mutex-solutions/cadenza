package markdown

import (
	"bytes"
	"slices"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxInput is the most characters (runes) rendered; the rest is cut off.
const MaxInput = library.MaxCanvasBody

var _ library.Renderer = (*Renderer)(nil)

// Renderer turns markdown into sanitized HTML. It is safe for concurrent use.
type Renderer struct {
	// md is by whether tables and marks (bold, italic, struck) are drawn;
	// text over maxTableCells or maxMarks goes without. lines is for notes
	// (RenderNote).
	md map[drawn]goldmark.Markdown
}

type drawn struct{ tables, marks, lines bool }

// New returns a Renderer with GitHub-flavored tables, strikethrough,
// autolinks and task lists.
func New() *Renderer {
	r := &Renderer{md: map[drawn]goldmark.Markdown{}}
	either := []bool{true, false}
	for _, tables := range either {
		for _, marks := range either {
			for _, lines := range either {
				d := drawn{tables: tables, marks: marks, lines: lines}
				r.md[d] = newMarkdown(d)
			}
		}
	}
	return r
}

func newMarkdown(d drawn) goldmark.Markdown {
	blocks := parser.DefaultBlockParsers()
	for i, p := range blocks {
		switch p.Value {
		case parser.NewBlockquoteParser():
			blocks[i].Value = boundedQuotes{parser.NewBlockquoteParser()}
		case parser.NewListParser():
			blocks[i].Value = boundedLists{parser.NewListParser()}
		}
	}
	inline := parser.DefaultInlineParsers()
	for i, p := range inline {
		if p.Value == parser.NewLinkParser() {
			inline[i].Value = boundedLinks{parser.NewLinkParser()}
		}
	}
	ext := []goldmark.Extender{extension.Linkify, extension.TaskList}
	if d.tables {
		ext = append(ext, extension.Table)
	}
	if d.marks {
		ext = append(ext, extension.Strikethrough)
	} else {
		inline = slices.DeleteFunc(inline, func(p util.PrioritizedValue) bool { return p.Value == parser.NewEmphasisParser() })
	}
	trees := []util.PrioritizedValue{util.Prioritized(linkPolicy{}, 1000)}
	var draw []renderer.Option
	if d.lines {
		blocks = lineBlocks(blocks)
		trees = append(trees, util.Prioritized(plainAlt{}, 999))
		draw = append(draw, html.WithHardWraps(), renderer.WithNodeRenderers(util.Prioritized(codeLines{html.NewConfig()}, 500)))
	}
	return goldmark.New(
		goldmark.WithRendererOptions(draw...),
		goldmark.WithParser(parser.NewParser(
			parser.WithBlockParsers(blocks...),
			parser.WithInlineParsers(inline...),
			parser.WithParagraphTransformers(util.Prioritized(boundedReferences{}, 100)),
		)),
		goldmark.WithExtensions(ext...),
		goldmark.WithParserOptions(
			parser.WithASTTransformers(trees...),
		),
		// Unsafe is deliberately not enabled: raw HTML is dropped.
	)
}

// Render returns sanitized HTML for markdown. Input longer than MaxInput
// characters is truncated first. It never fails; on an internal error it
// returns an empty string.
func (r *Renderer) Render(markdown string) string {
	return r.convert(markdown, false, parser.NewContext())
}

func (r *Renderer) convert(markdown string, lines bool, ctx parser.Context) string {
	src := []byte(truncate(markdown, MaxInput))
	md := r.md[drawn{tables: tableCells(src) <= maxTableCells, marks: marks(src) <= maxMarks, lines: lines}]
	var buf bytes.Buffer
	if err := md.Convert(src, &buf, parser.WithContext(ctx)); err != nil {
		return ""
	}
	return buf.String()
}

// maxTableCells is the most table cells rendered; past it tables stay text.
// Rows are filled up to the header's width, so a wide header over many short
// rows would make gigabytes of HTML.
const maxTableCells = 200_000

// tableCells is an upper bound on the cells of src's tables: the widest line
// times the lines, per block.
func tableCells(src []byte) int {
	total, lines, widest := 0, 0, 0
	for line := range bytes.Lines(src) {
		if len(bytes.TrimSpace(line)) == 0 {
			total, lines, widest = total+lines*widest, 0, 0
			continue
		}
		lines++
		if n := bytes.Count(line, []byte{'|'}); n > 0 {
			widest = max(widest, n+1)
		}
	}
	return total + lines*widest
}

// maxMarks is the most runs of *, _ and ~ in one block rendered as bold,
// italic and struck text; past it they stay as typed. Each one that closes
// nothing is compared with all before it: 50,000 took 8 s.
const maxMarks = 10_000

// marks is an upper bound on the runs in one paragraph of src: the most
// between two blank lines.
func marks(src []byte) int {
	most, runs := 0, 0
	for line := range bytes.Lines(src) {
		if len(bytes.TrimSpace(line)) == 0 {
			runs = 0
			continue
		}
		var last byte
		for _, c := range line {
			if c != last && (c == '*' || c == '_' || c == '~') {
				runs++
			}
			last = c
		}
		most = max(most, runs)
	}
	return most
}

// filesKey carries the post's files (what an image may be written as, to
// sha256) into the link policy.
var filesKey = parser.NewContextKey()

// RenderFiles is Render for a canvas with attached files: an image whose
// destination is a key of files (as written, or with "./") points at that
// file instead, as cadenza-file:<sha256> (library.FileScheme).
func (r *Renderer) RenderFiles(markdown string, files map[string]string) string {
	if len(files) == 0 {
		return r.Render(markdown)
	}
	ctx := parser.NewContext()
	ctx.Set(filesKey, files)
	return r.convert(markdown, false, ctx)
}

// truncate cuts s to at most n runes, never splitting a rune.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}
