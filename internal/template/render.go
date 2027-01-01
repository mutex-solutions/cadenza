package template

import (
	"bytes"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Renderer turns short markdown into sanitized HTML. It matches
// library.Renderer; the server passes its markdown adapter.
type Renderer interface {
	Render(markdown string) string
}

// View is the data the web and Android viewers draw. It is self-describing,
// so a viewer needs no template lookup:
//
//	{
//	  "template": "ui-change",
//	  "version": 1,
//	  "slots": [
//	    {"name": "summary", "block": "text", "label": "Summary",
//	     "value": {"md": "Promo field **below** total", "html": "<p>Promo field <strong>below</strong> total</p>"}},
//	    {"name": "after", "block": "image", "label": "After",
//	     "value": {"file": {"sha256": "…", "size": 1234, "type": "image/webp", "name": "after.webp"}}},
//	    {"name": "changes", "block": "list", "label": "Changes",
//	     "value": [{"md": "Promo field moved", "html": "<p>Promo field moved</p>"}]}
//	  ]
//	}
//
// Slots come in template order; empty slots are left out. Each value has the
// block's data shape (see the Block constants) with defaults filled in
// (callout "tone" is "info", checklist "done" is false), and every markdown
// field replaced by {"md": source, "html": sanitized HTML}. The markdown
// fields are: the text block value, callout "text", each list item,
// checklist item "text" and choices item "text". Everything else (captions,
// titles, labels, table cells, code) is plain text.
type View struct {
	Template string `json:"template"`
	Version  int    `json:"version,omitempty"`
	// Title is the title the template or block had in that version. It stays
	// before the slots, for ViewTitle.
	Title string     `json:"title,omitempty"`
	Slots []ViewSlot `json:"slots"`
	// Pages groups the slots into pages, in reading order: every slot is on
	// exactly one. Absent when the post has no pages. A viewer that does not
	// know it shows every slot, one below the other.
	Pages []Page `json:"pages,omitempty"`
}

// UnmarshalJSON reads a View. Its pages may come from another server: when
// they, or a slot's heading or fold, have the wrong type, the View is read as
// a viewer from before pages reads it, with every slot.
func (v *View) UnmarshalJSON(data []byte) error {
	if v.read(data, false) == nil {
		return nil
	}
	return v.read(data, true) // a number can be too large for a float
}

// read is UnmarshalJSON; with numbers, figures stay as they were written
// (json.Number), for text that must not round them.
func (v *View) read(data []byte, numbers bool) error {
	unmarshal := func(to any) error {
		dec := json.NewDecoder(bytes.NewReader(data))
		if numbers {
			dec.UseNumber()
		}
		return dec.Decode(to)
	}
	type plain View
	var p plain
	if unmarshal(&p) == nil {
		*v = View(p)
		return nil
	}
	var flat struct {
		Template string `json:"template"`
		Version  int    `json:"version"`
		Slots    []struct {
			Name  string `json:"name"`
			Block Block  `json:"block"`
			Label string `json:"label"`
			Value any    `json:"value"`
		} `json:"slots"`
	}
	if err := unmarshal(&flat); err != nil {
		return err
	}
	*v = View{Template: flat.Template, Version: flat.Version, Slots: make([]ViewSlot, 0, len(flat.Slots))}
	for _, s := range flat.Slots {
		v.Slots = append(v.Slots, ViewSlot{Name: s.Name, Block: s.Block, Label: s.Label, Value: s.Value})
	}
	return nil
}

// ViewSlot is one filled slot in a View.
type ViewSlot struct {
	// Added slots belong to the page rather than its template.
	Added bool   `json:"added,omitempty"`
	Name  string `json:"name"`
	Block Block  `json:"block"`
	Label string `json:"label"`
	Value any    `json:"value"`
	// Heading and Folded are set in a view with pages. Heading is the part's
	// own heading; Label then also names the page, for viewers that show no
	// pages. Folded shows only the heading until it is opened.
	Heading string `json:"heading,omitempty"`
	Folded  bool   `json:"folded,omitempty"`
}

// Markdown is how a markdown field appears in a View.
type Markdown struct {
	MD   string `json:"md"`
	HTML string `json:"html"`
	// Lines says that each line of MD is a line of HTML, because a person
	// typed it (Typed). A server that makes the HTML again keeps to it.
	Lines bool `json:"lines,omitempty"`
}

// Render validates stored data (Remote mode) and returns it as View JSON,
// with markdown turned into HTML by r.
func (d Definition) Render(data json.RawMessage, r Renderer) (json.RawMessage, error) {
	c, vals := d.check(data, Remote)
	return d.renderView(c, vals, r)
}

// RenderedPost collects everything a post needs from the same checked slots.
type RenderedPost struct {
	HTML     map[string]string
	View     json.RawMessage
	Files    []media.FileRef
	Question string
	Choices  []string
}

// RenderPost checks stored data once, including the file references used by
// the view. A template without a question leaves Question empty.
func (d Definition) RenderPost(data json.RawMessage, r Renderer) (RenderedPost, error) {
	c, vals := d.check(data, Remote)
	view, err := d.renderView(c, vals, r)
	if err != nil {
		return RenderedPost{}, err
	}
	text, choices := d.question(vals)
	return RenderedPost{HTML: c.res.HTML, View: view, Files: c.res.Refs, Question: text, Choices: choices}, nil
}

func (d Definition) renderView(c *checker, vals map[string]any, r Renderer) (json.RawMessage, error) {
	if err := c.err(d.subject()); err != nil {
		return nil, err
	}
	r, made := boundView(r)
	v := View{Template: d.Name, Title: d.Title, Version: d.Version, Slots: []ViewSlot{}}
	for _, s := range d.Slots {
		val, ok := vals[s.Name]
		if !ok {
			continue
		}
		if !s.Block.Valid() && d.blocks != nil {
			s.Block = BlockWebpage
		}
		v.Slots = append(v.Slots, ViewSlot{Name: s.Name, Block: s.Block, Label: s.Label, Value: renderValue(val, r), Folded: s.Folded})
	}
	if err := made.err(); err != nil {
		return nil, err
	}
	if v.Slots, v.Pages = d.paginate(v.Slots); v.Pages != nil {
		where := map[string]string{}
		for _, s := range d.Slots {
			where[s.Name] = s.place()
		}
		lc := &checker{mode: Remote}
		checkInnerLinks(lc, v.Slots, v.Pages, where)
		if err := lc.err(d.subject()); err != nil {
			return nil, err
		}
	}
	out, err := encode(v)
	if err != nil {
		return nil, kernel.Internal(err, "template: encoding view")
	}
	return out, nil
}

// renderValue replaces markdown strings with Markdown, recursively.
func renderValue(v any, r Renderer) any {
	switch x := v.(type) {
	case markdown:
		return newMarkdown(string(x), r)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = renderValue(val, r)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = renderValue(val, r)
		}
		return out
	}
	return v
}

// encode marshals v without escaping <, > and &, which code and diffs use a lot.
func encode(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
