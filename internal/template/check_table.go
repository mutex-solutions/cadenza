// Checks for the tabular blocks: table and metrics.

package template

import (
	"encoding/json"
	"fmt"
)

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
