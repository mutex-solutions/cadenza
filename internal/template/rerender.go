package template

import (
	"encoding/json"
)

// Rerender returns a stored View with every markdown field's HTML made
// again here from its source, by r. A View made on another server carries
// that server's HTML, which is never trusted: only its markdown is kept.
// Slots of unknown blocks are dropped; data that is not a View is refused.
func Rerender(view json.RawMessage, r Renderer) (json.RawMessage, error) {
	var v View
	if err := json.Unmarshal(view, &v); err != nil {
		return nil, err
	}
	slots := make([]ViewSlot, 0, len(v.Slots))
	for _, s := range v.Slots {
		if !s.Block.Valid() {
			continue
		}
		s.Value = rerenderValue(s.Block, s.Value, r)
		slots = append(slots, s)
	}
	v.Slots = slots
	return encode(v)
}

// rerenderValue remakes the markdown fields of one block's value (see View).
func rerenderValue(b Block, v any, r Renderer) any {
	switch b {
	case BlockText:
		return markdownField(v, r)
	case BlockCallout:
		if m, ok := v.(map[string]any); ok {
			m["text"] = markdownField(m["text"], r)
		}
	case BlockList:
		if items, ok := v.([]any); ok {
			for i := range items {
				items[i] = markdownField(items[i], r)
			}
		}
	case BlockChecklist, BlockChoices:
		if items, ok := v.([]any); ok {
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					m["text"] = markdownField(m["text"], r)
				}
			}
		}
	}
	return v
}

// markdownField is {"md", "html"} with the HTML rendered from md here.
// Anything else in its place becomes empty markdown.
func markdownField(v any, r Renderer) Markdown {
	md := ""
	switch x := v.(type) {
	case map[string]any:
		md, _ = x["md"].(string)
	case string:
		md = x
	}
	if md == "" {
		return Markdown{}
	}
	return Markdown{MD: md, HTML: r.Render(md)}
}
