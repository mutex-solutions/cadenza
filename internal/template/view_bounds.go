package template

import (
	"bytes"
	"maps"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// Added blocks were filled separately. They use a place in the view but
// neither a slot nor data from the original template.
type viewBounds struct {
	parts    int
	document bool
	single   bool // SingleBlock takes the value without a slot name
	used     int
}

func (v View) slotLimit() int {
	if v.Template == LayoutName && len(v.Slots) <= MaxLayoutBlocks && len(v.Pages) > 1 {
		pages := keptPages(v.Pages, v.Slots)
		if len(pages) > 1 && !slices.ContainsFunc(pages, func(p Page) bool { return len(p.Slots) > MaxSlots }) {
			return MaxLayoutBlocks
		}
	}
	return MaxSlots
}

func limitsOf(v View) viewBounds {
	limit := v.slotLimit()
	b := viewBounds{used: 1} // the opening brace of the data object
	ordinary := 0
	for _, s := range v.Slots {
		if !s.Added {
			ordinary++
			if ordinary > limit {
				break
			}
			b.single = ordinary == 1 && s.Name == "block" && s.Block == BlockWebpage && len(v.Pages) == 0
			b.document = ordinary == 1 && s.Block == BlockText && len(v.Pages) == 0 && v.Template != LayoutName
		}
		b.parts++
		if b.parts == MaxLayoutBlocks {
			break
		}
	}
	return b
}

// Count the shortest source that can give this view, not the filled labels,
// HTML or default fields. A comma between slots costs as much as the closing brace.
func (b *viewBounds) overData(s ViewSlot) string {
	source := s.sourceValue()
	separate := s.Added || b.single
	if !separate {
		source = map[string]any{s.Name: source}
	}
	raw, err := encode(source)
	if err != nil {
		return "unreadable data"
	}
	n := sourceBytes(raw)
	if separate {
		return overDataBytes(n, dataLimit(s.Block == BlockText))
	}
	total := b.used + n - 1 // opening brace already counted
	if over := overDataBytes(total, dataLimit(b.document)); over != "" {
		return over
	}
	b.used = total
	return ""
}

// JSON escapes the two line separators even when written as UTF-8. Skip
// escaped backslashes: a literal backslash followed by u2028 is not one.
func sourceBytes(raw []byte) int {
	n := len(raw)
	for {
		i := bytes.IndexByte(raw, '\\')
		if i < 0 {
			return n
		}
		raw = raw[i:]
		if bytes.HasPrefix(raw, []byte(`\u2028`)) || bytes.HasPrefix(raw, []byte(`\u2029`)) {
			n -= 3
		}
		raw = raw[2:]
	}
}

func (s ViewSlot) sourceValue() any {
	value := s.Value
	switch s.Block {
	case BlockFile, BlockWebpage:
		return s.fileSource()
	case BlockCallout:
		m, _ := value.(map[string]any)
		m = maps.Clone(m)
		if m["tone"] == "info" {
			delete(m, "tone")
		}
		value = m
	case BlockList, BlockChecklist, BlockChoices:
		items, _ := value.([]any)
		items = slices.Clone(items)
		if s.Block != BlockList {
			for i, it := range items {
				if m, ok := it.(map[string]any); ok {
					items[i] = maps.Clone(m)
				}
			}
		}
		value = items
	}
	value = mapMarkdown(s.Block, value, func(v any) any {
		if m, ok := v.(map[string]any); ok {
			return m["md"]
		}
		return v
	})
	if s.Block == BlockChecklist {
		items, _ := value.([]any)
		for i, it := range items {
			if m, ok := it.(map[string]any); ok && m["done"] == false {
				items[i] = m["text"]
			}
		}
	}
	return value
}

func (s ViewSlot) fileSource() any {
	m, _ := s.Value.(map[string]any)
	file, _ := m["file"].(map[string]any)
	switch s.Block {
	case BlockFile:
		// A client can send either the shown type or the stored type.
		ref := media.FileRef{Name: text(file["name"]), Type: text(file["type"])}
		if shown := ref.Shown(); len(shown.Type) < len(ref.Type) {
			m, file = maps.Clone(m), maps.Clone(file)
			file["type"] = shown.Type
			m["file"] = file
			return m
		}
	case BlockWebpage:
		block, _ := file["block"].(map[string]any)
		if data, ok := block["data"]; ok {
			return data
		}
	}
	return s.Value
}
