package markdown

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/util"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxInput is the most characters (runes) rendered; the rest is cut off.
const MaxInput = 50_000

var _ library.Renderer = (*Renderer)(nil)

// Renderer turns markdown into sanitized HTML. It is safe for concurrent use.
type Renderer struct {
	md goldmark.Markdown
}

// New returns a Renderer with GitHub-flavored tables, strikethrough,
// autolinks and task lists.
func New() *Renderer {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.Table,
			extension.Strikethrough,
			extension.Linkify,
			extension.TaskList,
		),
		goldmark.WithParserOptions(
			parser.WithASTTransformers(util.Prioritized(linkPolicy{}, 1000)),
		),
		// Unsafe is deliberately not enabled: raw HTML is dropped.
	)
	return &Renderer{md: md}
}

// Render returns sanitized HTML for markdown. Input longer than MaxInput
// characters is truncated first. It never fails; on an internal error it
// returns an empty string.
func (r *Renderer) Render(markdown string) string {
	src := []byte(truncate(markdown, MaxInput))
	var buf bytes.Buffer
	if err := r.md.Convert(src, &buf); err != nil {
		return ""
	}
	return buf.String()
}

// FileScheme marks an image that is one of the post's own files:
// cadenza-file:<sha256>. The apps resolve it to a signed link, as they do
// for attachments; a link to a bare file name would not load anywhere.
const FileScheme = "cadenza-file:"

// filesKey carries the post's files (name to sha256) into the link policy.
var filesKey = parser.NewContextKey()

// RenderFiles is Render for a canvas with attached files: an image whose
// destination is one of the files' names (as written, or with "./") points
// at that file instead, as cadenza-file:<sha256>.
func (r *Renderer) RenderFiles(markdown string, files map[string]string) string {
	if len(files) == 0 {
		return r.Render(markdown)
	}
	ctx := parser.NewContext()
	ctx.Set(filesKey, files)
	src := []byte(truncate(markdown, MaxInput))
	var buf bytes.Buffer
	if err := r.md.Convert(src, &buf, parser.WithContext(ctx)); err != nil {
		return ""
	}
	return buf.String()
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
