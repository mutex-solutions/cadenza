package markdown

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/util"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxInput is the most characters (runes) rendered; the rest is cut off. It
// is the longest text the server accepts, so nothing published is cut.
const MaxInput = library.MaxCanvasBody

var _ library.Renderer = (*Renderer)(nil)

// Renderer turns markdown into sanitized HTML. It is safe for concurrent use.
type Renderer struct {
	md      goldmark.Markdown
	noTable goldmark.Markdown // for text over maxTableCells
}

// New returns a Renderer with GitHub-flavored tables, strikethrough,
// autolinks and task lists.
func New() *Renderer {
	rest := []goldmark.Extender{extension.Strikethrough, extension.Linkify, extension.TaskList}
	return &Renderer{md: newMarkdown(append([]goldmark.Extender{extension.Table}, rest...)...), noTable: newMarkdown(rest...)}
}

func newMarkdown(ext ...goldmark.Extender) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(ext...),
		goldmark.WithParserOptions(
			parser.WithASTTransformers(util.Prioritized(linkPolicy{}, 1000)),
		),
		// Unsafe is deliberately not enabled: raw HTML is dropped.
	)
}

// Render returns sanitized HTML for markdown. Input longer than MaxInput
// characters is truncated first. It never fails; on an internal error it
// returns an empty string.
func (r *Renderer) Render(markdown string) string {
	return r.convert(markdown, parser.NewContext())
}

func (r *Renderer) convert(markdown string, ctx parser.Context) string {
	src := []byte(truncate(markdown, MaxInput))
	md := r.md
	if tableCells(src) > maxTableCells {
		md = r.noTable
	}
	var buf bytes.Buffer
	if err := md.Convert(src, &buf, parser.WithContext(ctx)); err != nil {
		return ""
	}
	return buf.String()
}

// maxTableCells is the most table cells rendered; tables past it stay plain
// text. A row is filled up to its header's width, so a wide header over many
// one-letter rows makes gigabytes of HTML from 100,000 characters. A table
// with every cell written has at most half as many cells as characters.
const maxTableCells = 200_000

// tableCells is an upper bound on the cells of src's tables: in each run of
// lines without a blank one, the widest line times the lines.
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
	return r.convert(markdown, ctx)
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
