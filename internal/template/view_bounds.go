package template

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	paged    bool // the page map fits the parts, so all pages share MaxPagedFiles
	files    int
}

// maxFileRecord is more than a file's record takes without the data of the
// block it was made from: names, hashes and up to ten pictures.
const maxFileRecord = 16 << 10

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
	b := viewBounds{used: 1, paged: v.paged()} // used has the opening brace of the data object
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

// paged reports whether the view is drawn as pages: its map fits the parts of
// known blocks, which are the ones drawn.
func (v View) paged() bool {
	if len(v.Pages) == 0 {
		return false
	}
	known := slices.DeleteFunc(slices.Clone(v.Slots), func(s ViewSlot) bool { return !s.Block.Valid() })
	return keptPages(v.Pages, known) != nil
}

// overFiles counts every file on the pages, one shown twice counts twice. An
// added part was filled separately, so its files are not among them. Files of
// a part that is over the limit don't count, so a later one may still fit.
func (b *viewBounds) overFiles(s ViewSlot) string {
	if !b.paged || s.Added || !s.Block.Valid() {
		return ""
	}
	n := b.files
	fileVisitor(func(map[string]any, media.FileRef) { n++ }).block(s.Block, s.Value)
	if n > MaxPagedFiles {
		return overPagedFiles(n)
	}
	b.files = n
	return ""
}

func overPagedFiles(n int) string {
	return fmt.Sprintf("%d files; the limit is %d across all pages", n, MaxPagedFiles)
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
		if data, ok := block["data"]; ok && onlyFileRecord(m) {
			return data
		}
	}
	return s.Value
}

// onlyFileRecord reports whether value has nothing beside the record of its
// file, which this server writes and no sender counts as data.
func onlyFileRecord(value map[string]any) bool {
	file, _ := value["file"].(map[string]any)
	block, _ := file["block"].(map[string]any)
	if len(value) != 1 {
		return false
	}
	block, file = maps.Clone(block), maps.Clone(file)
	delete(block, "data")
	file["block"] = block
	raw, err := encode(file)
	if err != nil || len(raw) > maxFileRecord {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(new(media.FileRef)) == nil
}
