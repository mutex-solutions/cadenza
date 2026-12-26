// Checks for the text blocks: text, callout, checklist and list.

package template

import (
	"fmt"
	"slices"
	"strings"
)

func checkText(c *checker, where string, v any, lim int) any {
	if _, ok := v.(string); !ok {
		c.need(where, specs[BlockText].noun, specs[BlockText].shape)
		return nil
	}
	s, ok := c.str(where, v, lim, true)
	if !ok {
		return nil
	}
	return markdown(s)
}

func checkCallout(c *checker, where string, v any, lim int) any {
	shape := specs[BlockCallout].shape
	m, ok := c.obj(where, v, specs[BlockCallout].noun, shape, "tone", "text")
	if !ok {
		return nil
	}
	out := map[string]any{"tone": "info"}
	if t, present := m["tone"]; present && t != nil {
		if s, isStr := t.(string); !isStr || !slices.Contains(Tones, s) {
			c.add(fmt.Sprintf("%s has tone %s", where, compact(t)), "use one of: "+strings.Join(Tones, ", "))
		} else {
			out["tone"] = s
		}
	}
	if t, ok := c.field(m, where, "text", shape); ok {
		if s, ok := c.str(where+` field "text"`, t, lim, true); ok {
			out["text"] = markdown(s)
		}
	}
	return out
}

func checkChecklist(c *checker, where string, v any, lim int) any {
	shape := specs[BlockChecklist].shape
	a, ok := c.arr(where, v, specs[BlockChecklist].noun, shape, lim)
	if !ok {
		return nil
	}
	out := make([]any, 0, len(a))
	for i, it := range a {
		w := item(where, i)
		if _, plain := it.(string); plain { // a step not done yet
			if s, ok := c.str(w, it, MaxTextChars, true); ok {
				out = append(out, map[string]any{"done": false, "text": markdown(s)})
			}
			continue
		}
		m, ok := c.obj(w, it, "a checklist item", `{"text": "Write tests", "done": false}`, "text", "done")
		if !ok {
			continue
		}
		o := map[string]any{"done": false}
		if t, ok := c.field(m, w, "text", `{"text": "Write tests", "done": false}`); ok {
			if s, ok := c.str(w+` field "text"`, t, MaxTextChars, true); ok {
				o["text"] = markdown(s)
			}
		}
		if d, present := m["done"]; present && d != nil {
			if b, isBool := d.(bool); isBool {
				o["done"] = b
			} else {
				c.add(w+` field "done" must be true or false`, `pass "done": true or "done": false`)
			}
		}
		out = append(out, o)
	}
	return out
}

func checkList(c *checker, where string, v any, lim int) any {
	a, ok := c.arr(where, v, specs[BlockList].noun, specs[BlockList].shape, lim)
	if !ok {
		return nil
	}
	out := make([]any, 0, len(a))
	for i, it := range a {
		if s, ok := c.str(item(where, i), it, MaxTextChars, true); ok {
			out = append(out, markdown(s))
		}
	}
	return out
}
