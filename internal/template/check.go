package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// markdown marks a normalized string that Render turns into {"md", "html"}.
type markdown string

// checkBlock validates one filled slot and returns its normalized value, or
// nil when it has problems.
func checkBlock(c *checker, s Slot, v any) any {
	spec := specs[s.Block]
	lim := spec.max
	if s.Max > 0 {
		lim = s.Max
	}
	top := s.place()
	n := len(c.problems) + c.extra
	var out any
	switch s.Block {
	case BlockText:
		out = checkText(c, top, v, lim)
	case BlockCallout:
		out = checkCallout(c, top, v, lim)
	case BlockChecklist:
		out = checkChecklist(c, top, v, lim)
	case BlockList:
		out = checkList(c, top, v, lim)
	case BlockImage, BlockVideo, BlockWebpage, BlockFile:
		out = c.fileValue(top, v, s.Block)
	case BlockGallery:
		out = checkGallery(c, top, v, lim)
	case BlockCompare:
		out = checkCompare(c, top, v)
	case BlockChart:
		out = checkChart(c, top, v)
	case BlockTable:
		out = checkTable(c, top, v, lim)
	case BlockMetrics:
		out = checkMetrics(c, top, v, lim)
	case BlockCode:
		out = checkCode(c, top, v)
	case BlockDiff:
		out = checkDiff(c, top, v)
	case BlockDiagram:
		out = checkDiagram(c, top, v)
	case BlockLinks:
		out = checkLinks(c, top, v, lim)
	case BlockChoices:
		out = checkChoices(c, top, v, lim)
	}
	if len(c.problems)+c.extra != n {
		return nil
	}
	return out
}

// compact renders a JSON value briefly for error messages.
func compact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // values here came from decodeJSON, so they always encode
	s := strings.TrimSpace(buf.String())
	if len(s) > 60 {
		s = kernel.ClipBytes(s, 57) + "..."
	}
	return s
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func checkTable(c *checker, where string, v any, lim int) any {
	shape := specs[BlockTable].shape
	m, ok := c.obj(where, v, specs[BlockTable].noun, shape, "columns", "rows")
	if !ok {
		return nil
	}
	out := map[string]any{}
	var ncols int
	if cv, ok := c.field(m, where, "columns", shape); ok {
		cw := where + ` field "columns"`
		if cols, ok := c.arr(cw, cv, "a list of column names", `["Name", "Value"]`, MaxTableColumns); ok {
			ncols = len(cols)
			names := make([]any, 0, len(cols))
			for i, col := range cols {
				if s, ok := c.str(item(cw, i), col, MaxShortChars, true); ok {
					names = append(names, s)
				}
			}
			out["columns"] = names
		}
	}
	rv, ok := c.field(m, where, "rows", shape)
	if !ok {
		return out
	}
	rw := where + ` field "rows"`
	rows, ok := rv.([]any)
	if !ok {
		c.need(rw, "a list of rows", `[["a", 1], ["b", 2]]`)
		return out
	}
	if len(rows) > lim {
		c.add(fmt.Sprintf("%s has %d rows; the limit is %d", where, len(rows), lim),
			fmt.Sprintf("keep the %d most important rows, or show the full table as a file", lim))
		return out
	}
	outRows := make([]any, 0, len(rows))
	for i, r := range rows {
		w := fmt.Sprintf("%s row %d", where, i+1)
		cells, ok := r.([]any)
		if !ok {
			c.need(w, "a list of cells", `["a", 1]`)
			continue
		}
		if ncols > 0 && len(cells) != ncols {
			c.add(fmt.Sprintf("%s has %d cells but there are %d columns", w, len(cells), ncols),
				"give every row one cell per column; use null for an empty cell")
			continue
		}
		for j, cell := range cells {
			switch x := cell.(type) {
			case nil, bool, json.Number:
			case string:
				c.str(fmt.Sprintf("%s cell %d", w, j+1), x, MaxCellChars, false)
			default:
				c.add(fmt.Sprintf("%s cell %d must be text, a number, true/false or null", w, j+1),
					"turn the cell into a string")
			}
		}
		outRows = append(outRows, cells)
	}
	out["rows"] = outRows
	return out
}

func checkMetrics(c *checker, where string, v any, lim int) any {
	shape := specs[BlockMetrics].shape
	a, ok := c.arr(where, v, specs[BlockMetrics].noun, shape, lim)
	if !ok {
		return nil
	}
	itemShape := `{"label": "p95 latency", "value": 120, "before": 340, "unit": "ms", "good": "down"}`
	out := make([]any, 0, len(a))
	for i, it := range a {
		w := item(where, i)
		m, ok := c.obj(w, it, "a key number", itemShape, "label", "value", "before", "unit", "delta", "good")
		if !ok {
			continue
		}
		o := map[string]any{}
		if l, ok := c.field(m, w, "label", itemShape); ok {
			if s, ok := c.str(w+` field "label"`, l, MaxShortChars, true); ok {
				o["label"] = s
			}
		}
		if val, ok := c.field(m, w, "value", itemShape); ok {
			if x, ok := c.numOrStr(w+` field "value"`, val); ok {
				o["value"] = x
			}
		}
		for _, k := range []string{"before", "delta"} {
			if val, present := m[k]; present && val != nil {
				if x, ok := c.numOrStr(fmt.Sprintf("%s field %q", w, k), val); ok {
					o[k] = x
				}
			}
		}
		c.optStr(m, o, w, "unit")
		if g, present := m["good"]; present && g != nil {
			if s, isStr := g.(string); isStr && (s == "up" || s == "down") {
				o["good"] = s
			} else {
				c.add(fmt.Sprintf(`%s field "good" is %s`, w, compact(g)),
					`use "up" when a higher number is better, "down" when lower is better`)
			}
		}
		out = append(out, o)
	}
	return out
}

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
			if list, ok := c.arr(kw, pv, "a list of short points", `["fast", "simple"]`, maxPoints); ok {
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
