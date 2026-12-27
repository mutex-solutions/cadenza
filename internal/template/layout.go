// A layout: pages of blocks an agent writes directly, with no template made
// first. It is checked and drawn as a template whose slots are its blocks.

package template

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// How a layout is named and sent.
const (
	// LayoutName is the template name an attachment laid out as pages
	// carries. No saved template can have it.
	LayoutName    = "@pages"
	LayoutVersion = 1
	// PagesKey is the one key of a layout's data: the list of pages.
	PagesKey = "$pages"
)

// Limits of a layout. Each page also holds at most MaxSlots blocks, and all
// of them at most MaxPagedFiles files.
const (
	MaxLayoutBlocks   = 96
	MaxPartLabelChars = 160
)

// LayoutExample is a small layout that posts as it is; help texts show it.
const LayoutExample = `{"$pages": [
  {"id": "start", "title": "Review", "blocks": [
    {"block": "text", "value": "Two changes. Start with the [plan](#plan) or go to the [risks](#plan/risks)."}]},
  {"id": "plan", "title": "Plan", "blocks": [
    {"name": "steps", "block": "list", "label": "Steps", "value": ["Move the promo field", "Check both apps"]},
    {"name": "risks", "block": "text", "label": "Risks", "folded": true, "value": "Old links may break. Back to the [start](#start)."}]}
]}`

const layoutFix = "see the example in `cadenza post --help`"

// Layout is checked pages of blocks, ready to validate and draw.
type Layout struct {
	def  Definition
	data json.RawMessage // the blocks' values keyed by name, as a template's data
}

// IsLayout reports whether data is laid out as pages: an object with PagesKey.
func IsLayout(data json.RawMessage) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil {
		return false
	}
	_, ok := obj[PagesKey]
	return ok
}

// ParseLayout reads {"$pages": [...]} and checks its pages, names and
// limits. Every problem comes back in one kernel.Invalid error with fixes.
// The blocks' values are checked by Validate and Render.
func ParseLayout(data json.RawMessage) (Layout, error) {
	return ParseLayoutWith(data, nil)
}

// ParseLayoutWith looks up custom blocks in free layouts.
func ParseLayoutWith(data json.RawMessage, blocks BlockLookup) (Layout, error) {
	c := &checker{mode: Local, blocks: blocks}
	l := Layout{def: Definition{Name: LayoutName, Version: LayoutVersion, layout: true, blocks: blocks}}
	values := l.parse(c, data)
	if err := c.err(l.def.subject()); err != nil {
		return Layout{}, err
	}
	flat, err := encode(values)
	if err != nil {
		return Layout{}, kernel.Internal(err, "template: encoding pages")
	}
	l.data = flat
	return l, nil
}

func (l *Layout) parse(c *checker, data json.RawMessage) map[string]any {
	if len(data) > MaxDataBytes {
		c.add(fmt.Sprintf("data is %s; the limit is %s", media.HumanSize(int64(len(data))), media.HumanSize(MaxDataBytes)),
			"make text shorter or move large content into a file")
		return nil
	}
	v, err := decodeJSON(data)
	if err != nil {
		c.add("data is not valid JSON: "+err.Error(), layoutFix)
		return nil
	}
	obj, _ := v.(map[string]any)
	for _, k := range sortedKeys(obj) {
		if k != PagesKey {
			c.add(fmt.Sprintf("%q is the only key a post without a template takes; got %q", PagesKey, k),
				"put content in blocks inside pages; "+layoutFix)
		}
	}
	pages, ok := obj[PagesKey].([]any)
	if !ok || len(pages) == 0 {
		c.add(fmt.Sprintf("%q must be a list of pages", PagesKey), layoutFix)
		return nil
	}
	if len(pages) > MaxPages {
		c.add(fmt.Sprintf("%d pages; the limit is %d", len(pages), MaxPages), "join pages, or post a second artifact")
		return nil
	}
	values := map[string]any{}
	ids, names := map[string]bool{}, partNames{given: map[string]bool{}, page: map[string]string{}}
	eachLayoutBlock(v, func(_ Block, m map[string]any) { names.given[text(m["name"])] = true })
	for i, pv := range pages {
		l.page(c, i, pv, ids, names, values)
	}
	if n := len(l.def.Slots); n > MaxLayoutBlocks {
		c.add(fmt.Sprintf("%d blocks; the limit is %d across all pages", n, MaxLayoutBlocks), "join blocks, or post a second artifact")
	}
	return values
}

func (l *Layout) page(c *checker, i int, pv any, ids map[string]bool, names partNames, values map[string]any) {
	where := fmt.Sprintf("page %d", i+1)
	m, ok := c.obj(where, pv, "a page", `{"id": "plan", "title": "Plan", "blocks": [...]}`, "id", "title", "group", "blocks")
	if !ok || !c.texts(where, m, "id", "title", "group") {
		return
	}
	p := Page{ID: text(m["id"]), Title: text(m["title"]), Group: text(m["group"])}
	checkPage(c, where, p, ids)
	where = fmt.Sprintf("page %q", p.ID)
	blocks, ok := m["blocks"].([]any)
	if !ok || len(blocks) == 0 {
		c.add(where+" has no blocks", `add "blocks": [{"block": "text", "value": "Some **markdown**"}]`)
		return
	}
	if len(blocks) > MaxSlots {
		c.add(fmt.Sprintf("%s has %d blocks; the limit is %d", where, len(blocks), MaxSlots), "join blocks, or add a page")
		return
	}
	for j, bv := range blocks {
		s, val, ok := layoutBlock(c, where, j, bv)
		if !ok {
			continue
		}
		if s.Name == "" {
			s.Name = names.make(p.ID, j+1)
		}
		if other, taken := names.page[s.Name]; taken {
			c.add(fmt.Sprintf("block name %q is used on page %q and page %q", s.Name, other, p.ID),
				"give each block its own name; names are unique in the whole post")
			continue
		}
		names.page[s.Name] = p.ID
		p.Slots = append(p.Slots, s.Name)
		l.def.Slots = append(l.def.Slots, s)
		values[s.Name] = val
	}
	l.def.Pages = append(l.def.Pages, p)
}

// partNames are the names of a layout's blocks: the ones the agent gave
// anywhere in it, and the page of each one read so far.
type partNames struct {
	given map[string]bool
	page  map[string]string
}

// make names a block that has no name after its page and its place there,
// "plan_2". It is a name an agent could give, and no other block has it.
func (n partNames) make(pageID string, place int) string {
	base, end := strings.ReplaceAll(pageID, "-", "_"), fmt.Sprintf("_%d", place)
	for i := 2; ; i++ {
		name := base[:min(len(base), maxSlotNameChars-len(end))] + end
		if _, taken := n.page[name]; !taken && !n.given[name] {
			return name
		}
		end = fmt.Sprintf("_%d_%d", place, i)
	}
}

// layoutBlock reads one block of a page as a slot and its value. The slot of
// a block without a name has none yet.
func layoutBlock(c *checker, page string, j int, bv any) (Slot, any, bool) {
	where := fmt.Sprintf("%s, block %d", page, j+1)
	shape := `{"name": "steps", "block": "list", "label": "Steps", "value": ["First", "Second"]}`
	m, ok := c.obj(where, bv, "a block", shape, "name", "block", "label", "folded", "value")
	if !ok || !c.texts(where, m, "name", "block", "label") {
		return Slot{}, nil, false
	}
	s := Slot{Name: text(m["name"]), Block: Block(text(m["block"])), Label: strings.TrimSpace(text(m["label"])), Required: true}
	n := len(c.problems) + c.extra
	if s.Name != "" {
		where = fmt.Sprintf("%s, block %q", page, s.Name)
		if len(s.Name) > maxSlotNameChars || !slotNameRE.MatchString(s.Name) {
			c.add(where+" has a name that is not allowed",
				`use up to 40 lowercase letters, digits and underscores, starting with a letter, e.g. "steps"`)
		}
	}
	s.where = where
	c.checkLayoutBlock(s, m["value"])
	if !plainLine(s.Label, MaxPartLabelChars) {
		c.add(fmt.Sprintf("%s has a label that is not one line of up to %d characters", where, MaxPartLabelChars), "shorten the label")
	}
	switch f := m["folded"].(type) {
	case nil:
	case bool:
		s.Folded = f
		if f && s.Label == "" {
			c.add(where+" is folded but has no label", `add "label": the line that shows while it is folded`)
		}
	default:
		c.add(where+` field "folded" must be true or false`, `pass "folded": true, or leave it out`)
	}
	val, present := m["value"]
	if (!present || val == nil) && (s.Block.Valid() || c.blocks != nil) {
		c.add(where+" has no value", fmt.Sprintf(`add "value": %s`, specs[s.Block].shape))
	}
	return s, val, len(c.problems)+c.extra == n
}

func (c *checker) checkLayoutBlock(s Slot, value any) {
	if !s.Block.Valid() {
		var known bool
		if _, object := value.(map[string]any); object && c.blocks != nil {
			_, _, known = c.blocks(string(s.Block))
		}
		if !known {
			c.add(fmt.Sprintf("%s has unknown block %q", s.where, s.Block), "use one of: "+blockNames())
		}
	}
}

// text is v when it is a string, else "".
func text(v any) string {
	s, _ := v.(string)
	return s
}

// Validate checks the blocks' values as Definition.Validate does.
func (l Layout) Validate(mode Mode) (Result, error) { return l.def.Validate(l.data, mode) }

// Render returns the layout as View JSON with its page map. A link to a
// page or part the layout does not have is refused.
func (l Layout) Render(r Renderer) (json.RawMessage, error) { return l.def.Render(l.data, r) }

// RenderPost renders the pages and collects their stored files in one pass.
func (l Layout) RenderPost(r Renderer) (RenderedPost, error) { return l.def.RenderPost(l.data, r) }

// ReplaceLayoutPaths swaps local paths for stored references in a layout's
// data, as Definition.ReplacePaths does for a template's.
func ReplaceLayoutPaths(data json.RawMessage, refs map[string]media.FileRef) (json.RawMessage, error) {
	v, err := decodeJSON(data)
	if err != nil {
		return nil, kernel.Invalid("data is not valid JSON: %s", err.Error()).WithFix(layoutFix)
	}
	eachLayoutBlock(v, func(b Block, m map[string]any) {
		if b.mayShowFiles() {
			m["value"] = replace(m["value"], refs)
		}
	})
	out, err := encode(v)
	if err != nil {
		return nil, kernel.Internal(err, "template: encoding data")
	}
	return out, nil
}

// eachLayoutBlock calls fn for every block object in decoded layout data.
func eachLayoutBlock(v any, fn func(b Block, block map[string]any)) {
	obj, _ := v.(map[string]any)
	pages, _ := obj[PagesKey].([]any)
	for _, pv := range pages {
		p, _ := pv.(map[string]any)
		blocks, _ := p["blocks"].([]any)
		for _, bv := range blocks {
			if m, ok := bv.(map[string]any); ok {
				fn(Block(text(m["block"])), m)
			}
		}
	}
}
