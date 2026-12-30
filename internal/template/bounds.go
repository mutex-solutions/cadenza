// The bounds of a view that wasn't made here: those of one written here, so
// that a page takes no longer to draw because of where its content is from.

package template

import (
	"cmp"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxPoints is how many pros, and how many cons, a choice has.
const maxPoints = 20

// leftOut stands on the page in place of a part over the bounds.
const leftOut = "This part is too large to show here."

// CheckBounds refuses a View with more parts, or a larger part, than one
// written here can have. It says nothing about the rest of its content.
func CheckBounds(view json.RawMessage) error {
	if tooManyViewParts(view) {
		return tooManyParts()
	}
	var v View
	if err := v.read(view, true); err != nil {
		return kernel.Invalid("invalid attachment view")
	}
	const fix = "split the artifact into several and send those"
	if over := overChars(v.Template, MaxShortChars); over != "" {
		return kernel.Invalid("the name of a filled template: %s", over).WithFix(fix)
	}
	bounds := limitsOf(v)
	if n := len(v.Slots); n > bounds.parts {
		// Older views stored the final notice without Added. Even at the
		// layout limit, the notice itself takes no place from the page.
		if n != bounds.parts+1 || !v.Slots[bounds.parts].isRestNotice() {
			return kernel.Invalid("a filled template has %d parts; the limit is %d", n, bounds.parts).WithFix(fix)
		}
		v.Slots[bounds.parts].Added = true
	}
	for _, s := range v.Slots {
		if over := bounds.over(s); over != "" {
			return kernel.Invalid("%s in a filled template: %s", s.Block, over).WithFix(fix)
		}
	}
	return nil
}

// LeftOut is the View called name that says that its content is too large.
func LeftOut(name string, r Renderer) json.RawMessage {
	out, _ := encode(View{Template: name, Slots: []ViewSlot{leftOutSlot("left_out", "", r)}}) // strings always encode
	return out
}

func leftOutSlot(name, label string, r Renderer) ViewSlot {
	return ViewSlot{Added: true, Name: name, Block: BlockText, Label: label, Value: Markdown{MD: leftOut, HTML: r.Render(leftOut)}}
}

func (s ViewSlot) isRestNotice() bool {
	m, _ := s.Value.(map[string]any)
	return s.Name == "left_out" && s.Block == BlockText && s.Label == "The rest" && m["md"] == leftOut
}

// over says what of the slot is more than its block holds, or "".
func (b *viewBounds) over(s ViewSlot) string {
	if over := s.overFields(b.document || s.Added); over != "" {
		return over
	}
	if over := b.overData(s); over != "" {
		return over
	}
	return b.overFiles(s)
}

func (s ViewSlot) overFields(document bool) string {
	if over := cmp.Or(overChars(s.Name, MaxShortChars), overChars(s.Label, MaxShortChars)); over != "" {
		return over
	}
	m, _ := s.Value.(map[string]any)
	if s.Block != BlockChart {
		if over := overShort(m, "language", "filename", "alt", "caption", "tone"); over != "" {
			return over
		}
	}
	switch s.Block {
	case BlockText:
		if document {
			return overChars(s.Value, MaxDocumentChars)
		}
		return overChars(s.Value, MaxTextChars)
	case BlockCallout:
		return overChars(m["text"], MaxTextChars)
	case BlockCode:
		return overChars(m["code"], MaxCodeChars)
	case BlockDiff:
		return overChars(m["diff"], MaxCodeChars)
	case BlockDiagram:
		return overChars(m["mermaid"], MaxMermaidChars)
	case BlockTable:
		return overTable(m)
	case BlockCompare:
		for _, side := range []string{"before", "after"} {
			image, _ := m[side].(map[string]any)
			if over := overShort(image, "alt"); over != "" {
				return over
			}
		}
	case BlockList, BlockChecklist, BlockLinks, BlockGallery, BlockMetrics, BlockChoices:
		return s.overList()
	}
	return ""
}

func (s ViewSlot) overList() string {
	items, _ := s.Value.([]any)
	if over := overItems(items, specs[s.Block].max); over != "" {
		return over
	}
	for _, it := range items {
		if over := overItem(it); over != "" {
			return over
		}
	}
	return ""
}

// overItem is over for one item of a list: a Markdown field, or an object
// with one and, for a choice, its points.
func overItem(it any) string {
	m, _ := it.(map[string]any)
	if over := overShort(m, "title", "alt", "caption", "label", "unit", "good", "before", "value", "delta"); over != "" {
		return over
	}
	if over := overChars(m["url"], MaxCellChars*2); over != "" {
		return over
	}
	if text, ok := m["text"]; ok {
		it = text
	}
	if over := overChars(it, MaxTextChars); over != "" {
		return over
	}
	for _, k := range []string{"pros", "cons"} {
		points, _ := m[k].([]any)
		if over := overStrings(points, maxPoints, MaxCellChars); over != "" {
			return over
		}
	}
	return ""
}

func overTable(m map[string]any) string {
	cols, _ := m["columns"].([]any)
	rows, _ := m["rows"].([]any)
	if over := overStrings(cols, MaxTableColumns, MaxShortChars); over != "" {
		return over
	}
	if over := overItems(rows, MaxTableRows); over != "" {
		return over
	}
	for _, r := range rows {
		cells, _ := r.([]any)
		if over := overStrings(cells, MaxTableColumns, MaxCellChars); over != "" {
			return over
		}
	}
	return ""
}

func overShort(m map[string]any, fields ...string) string {
	for _, key := range fields {
		if over := overChars(m[key], MaxShortChars); over != "" {
			return over
		}
	}
	return ""
}

func overStrings(items []any, count, chars int) string {
	if over := overItems(items, count); over != "" {
		return over
	}
	for _, item := range items {
		if over := overChars(item, chars); over != "" {
			return over
		}
	}
	return ""
}

func overItems(items []any, limit int) string {
	if len(items) > limit {
		return fmt.Sprintf("%d items; the limit is %d", len(items), limit)
	}
	return ""
}

// overChars is over for a text: a string, or a Markdown field's source.
func overChars(v any, limit int) string {
	if m, ok := v.(map[string]any); ok {
		v = m["md"]
	}
	if n := utf8.RuneCountInString(text(v)); n > limit {
		return fmt.Sprintf("%d characters; the limit is %d", n, limit)
	}
	return ""
}
