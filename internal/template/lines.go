package template

import (
	"encoding/json"
	"strings"
)

// lineRenderer is a Renderer that can also make each line of a text a line
// read (markdown.Renderer.RenderNote).
type lineRenderer interface {
	RenderNote(markdown string, files map[string]string) string
}

// written is a Renderer that knows how each field was written: typed line by
// line, or as Markdown, where a line break only wraps the text.
type written struct {
	Renderer
	typed map[string]bool // by the field's source
	other bool            // what holds for any other field
}

// Typed is r for the fields of a page a person fills in: each line typed is a
// line read, as in a note. A field that stands in old, the view being changed,
// keeps its way: an agent may have written it. old is empty for a new page.
func Typed(r Renderer, old json.RawMessage) Renderer { return written{r, linesOf(old), true} }

// AsWritten is r for a view that is made again: a field that keeps its lines
// in old keeps them.
func AsWritten(r Renderer, old json.RawMessage) Renderer { return written{r, linesOf(old), false} }

// linesOf says for each markdown field of a stored view whether it keeps its lines.
func linesOf(view json.RawMessage) map[string]bool {
	var v View
	if len(view) == 0 || json.Unmarshal(view, &v) != nil {
		return nil
	}
	out := map[string]bool{}
	for _, s := range v.Slots {
		mapMarkdown(s.Block, s.Value, func(field any) any {
			if m, ok := field.(map[string]any); ok {
				if md, ok := m["md"].(string); ok {
					out[md] = keepsLines(m)
				}
			}
			return field
		})
	}
	return out
}

func keepsLines(field map[string]any) bool {
	lines, _ := field["lines"].(bool)
	return lines
}

// newMarkdown is md as it appears in a View, by the way r knows for it.
func newMarkdown(md string, r Renderer) Markdown {
	w, ok := r.(written)
	if !ok {
		return drawMarkdown(md, r, false)
	}
	lines, known := w.typed[md]
	return drawMarkdown(md, w.Renderer, known && lines || !known && w.other)
}

func drawMarkdown(md string, r Renderer, lines bool) Markdown {
	if lr, ok := r.(lineRenderer); ok && lines && strings.Contains(md, "\n") {
		return Markdown{MD: md, HTML: lr.RenderNote(md, nil), Lines: true}
	}
	return Markdown{MD: md, HTML: r.Render(md)}
}
