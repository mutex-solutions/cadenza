// Transform only Markdown fields in stored template views, never arbitrary chart or file data.

package template

import (
	"bytes"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Rerender returns a stored View with every markdown field's HTML made
// again here from its source, by r. A View made on another server carries
// that server's HTML, which is never trusted: only its markdown is kept.
// Slots of unknown blocks are dropped; data that is not a View is refused.
// Parts over the bounds (CheckBounds) give way to a sentence that says so.
// A page map is kept when it still fits the slots; one that does not is
// dropped, and every slot stays.
func Rerender(view json.RawMessage, r Renderer) (json.RawMessage, error) {
	var v View
	if err := v.read(view, true); err != nil {
		return nil, err
	}
	v.Title = cleanTitle(v.Title)
	v.cleanNames()
	r, made := boundView(r)
	bounds := limitsOf(v)
	slots := make([]ViewSlot, 0, bounds.parts)
	for i, s := range v.Slots {
		if i == bounds.parts {
			slots = append(slots, leftOutSlot("left_out", "The rest", r))
			break
		}
		if !s.Block.Valid() {
			continue
		}
		if bounds.over(s) != "" {
			if overChars(s.Label, MaxShortChars) != "" {
				s.Label = ""
			}
			s.Block, s.Value = BlockText, map[string]any{"md": leftOut}
		}
		s.Value = mapMarkdown(s.Block, s.Value, func(v any) any { return markdownField(v, r) })
		slots = append(slots, s)
	}
	if err := made.err(); err != nil {
		return nil, err
	}
	v.Slots = slots
	// Pages that fit only what is left of the parts had no files counted.
	if v.Pages = keptPages(v.Pages, slots); !bounds.paged {
		v.Pages = nil
	}
	if v.Pages == nil {
		for i := range v.Slots {
			v.Slots[i].Heading, v.Slots[i].Folded = "", false
		}
	}
	for i := range v.Slots {
		s := &v.Slots[i]
		if !kernel.OneCleanLine(s.Label) {
			s.Label = CleanLine(s.Label)
		}
		if !plainLine(s.Heading, MaxShortChars) {
			s.Heading = ""
		}
		s.Folded = s.Folded && s.Heading != ""
	}
	return encode(v)
}

// cleanNames makes the names of a view and of its parts lines that hide
// nothing. A page names its parts, so its list changes with them.
func (v *View) cleanNames() {
	v.Template = CleanViewName(v.Template)
	for i := range v.Slots {
		v.Slots[i].Name = cleanPartName(v.Slots[i].Name)
	}
	for _, p := range v.Pages {
		for i, name := range p.Slots {
			p.Slots[i] = cleanPartName(name)
		}
	}
}

// CleanViewName is the name of a filled template as it is kept and shown: one
// clean line of at most MaxShortChars. A name this server gave stays as it is.
func CleanViewName(name string) string { return cleanName(name, "template") }

func cleanPartName(name string) string { return cleanName(name, "value") }

// cleanName is name as one short clean line, or instead when nothing of it is left.
func cleanName(name, instead string) string {
	if name == "" {
		return ""
	}
	if overChars(name, MaxShortChars) != "" {
		name = string([]rune(name)[:MaxShortChars])
	}
	if name = CleanLine(name); name == "" {
		return instead
	}
	return name
}

// WithoutHTML leaves the Markdown source in each slot, without its rendered copy.
func WithoutHTML(view json.RawMessage) (json.RawMessage, error) {
	return withoutHalf(view, "md", "html")
}

// WithoutSource leaves the rendered copy in each slot, without the Markdown
// it was made from: a reader is given what the page shows and no more. A
// field that was never rendered keeps its text, which is shown as it is.
func WithoutSource(view json.RawMessage) (json.RawMessage, error) {
	return withoutHalf(view, "html", "md")
}

// withoutHalf drops one half of every Markdown field that has the other.
func withoutHalf(view json.RawMessage, keep, drop string) (json.RawMessage, error) {
	var v map[string]any
	dec := json.NewDecoder(bytes.NewReader(view))
	dec.UseNumber() // Chart data can contain integers larger than float64 represents exactly.
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	changed := false
	strip := func(value any) any {
		m, _ := value.(map[string]any)
		if _, ok := m[keep].(string); ok {
			delete(m, drop)
			changed = true
		}
		return value
	}
	slots, _ := v["slots"].([]any)
	for _, slot := range slots {
		s, _ := slot.(map[string]any)
		block, _ := s["block"].(string)
		mapMarkdown(Block(block), s["value"], strip)
	}
	if !changed {
		return view, nil
	}
	return encode(v)
}

func mapMarkdown(b Block, v any, field func(any) any) any {
	mapText := func(item any) {
		if m, ok := item.(map[string]any); ok {
			if text := field(m["text"]); text != nil {
				m["text"] = text
			}
		}
	}
	switch b {
	case BlockText:
		return field(v)
	case BlockCallout:
		mapText(v)
	case BlockList:
		if items, ok := v.([]any); ok {
			for i := range items {
				items[i] = field(items[i])
			}
		}
	case BlockChecklist, BlockChoices:
		if items, ok := v.([]any); ok {
			for _, it := range items {
				mapText(it)
			}
		}
	}
	return v
}

// markdownField is {"md", "html"} with the HTML rendered from md here.
// Anything else in its place becomes empty markdown.
func markdownField(v any, r Renderer) Markdown {
	md, lines := "", false
	switch x := v.(type) {
	case map[string]any:
		md, _ = x["md"].(string)
		lines = keepsLines(x)
	case string:
		md = x
	}
	if md == "" {
		return Markdown{}
	}
	return drawMarkdown(md, r, lines)
}
