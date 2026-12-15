// Checks for the blocks that point elsewhere or ask: links and choices.

package template

import (
	"fmt"
	"net/url"
	"strings"
)

func checkLinks(c *checker, where string, v any, lim int) any {
	shape := specs[BlockLinks].shape
	a, ok := c.arr(where, v, specs[BlockLinks].noun, shape, lim)
	if !ok {
		return nil
	}
	itemShape := `{"title": "Go spec", "url": "https://go.dev/ref/spec"}`
	out := make([]any, 0, len(a))
	for i, it := range a {
		w := item(where, i)
		m, ok := c.obj(w, it, "a link", itemShape, "title", "url")
		if !ok {
			continue
		}
		o := map[string]any{}
		if t, ok := c.field(m, w, "title", itemShape); ok {
			if s, ok := c.str(w+` field "title"`, t, MaxShortChars, true); ok {
				o["title"] = s
			}
		}
		if u, ok := c.field(m, w, "url", itemShape); ok {
			if s, ok := c.str(w+` field "url"`, u, MaxCellChars*2, true); ok {
				if p, err := url.Parse(s); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
					c.add(fmt.Sprintf("%s has url %q, which is not an http or https address", w, s),
						`use a full address starting with https:// or http://`)
				} else {
					o["url"] = s
				}
			}
		}
		out = append(out, o)
	}
	return out
}

func checkChoices(c *checker, where string, v any, lim int) any {
	shape := specs[BlockChoices].shape
	a, ok := c.arr(where, v, specs[BlockChoices].noun, shape, lim)
	if !ok {
		return nil
	}
	if len(a) < MinChoices {
		c.add(fmt.Sprintf("%s has %d choice; at least %d are needed", where, len(a), MinChoices),
			"add another choice; a question needs something to choose between")
		return nil
	}
	itemShape := strings.TrimSuffix(strings.TrimPrefix(shape, "["), "]")
	seen := map[string]bool{}
	out := make([]any, 0, len(a))
	for i, it := range a {
		w := item(where, i)
		m, ok := c.obj(w, it, "a choice", itemShape, "title", "text", "pros", "cons")
		if !ok {
			continue
		}
		o := map[string]any{}
		if t, ok := c.field(m, w, "title", itemShape); ok {
			if s, ok := c.str(w+` field "title"`, t, MaxShortChars, true); ok {
				key := strings.ToLower(strings.TrimSpace(s))
				if seen[key] {
					c.add(fmt.Sprintf("%s has the same title as another choice: %q", w, s),
						"give each choice a different title")
				}
				seen[key] = true
				o["title"] = s
			}
		}
		if t, present := m["text"]; present && t != nil {
			if s, ok := c.str(w+` field "text"`, t, MaxTextChars, false); ok {
				o["text"] = markdown(s)
			}
		}
		for _, k := range []string{"pros", "cons"} {
			pv, present := m[k]
			if !present || pv == nil {
				continue
			}
			kw := fmt.Sprintf("%s field %q", w, k)
			if list, ok := c.arr(kw, pv, "a list of short points", `["fast", "simple"]`, 20); ok {
				pts := make([]any, 0, len(list))
				for j, p := range list {
					if s, ok := c.str(item(kw, j), p, MaxCellChars, true); ok {
						pts = append(pts, s)
					}
				}
				o[k] = pts
			}
		}
		out = append(out, o)
	}
	return out
}
