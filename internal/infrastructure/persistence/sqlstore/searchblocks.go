// The words a person reads in a filled block: what search inside the content
// indexes of it. Settings (a callout's tone, a chart's drawing rules), links'
// addresses and file references are not shown as words, so they are left out.

package sqlstore

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/template"
)

// blockFields are the fields of a block's value, or of each of its items,
// that hold words, in the order they are drawn. Of a block not here,
// blockText takes every string.
var blockFields = map[template.Block][]string{
	template.BlockCallout:   {"text"},
	template.BlockChecklist: {"text"},
	template.BlockGallery:   {"caption"},
	template.BlockCompare:   {"caption"},
	template.BlockTable:     {"columns", "rows"},
	template.BlockMetrics:   {"label", "value", "before", "delta", "unit"},
	template.BlockCode:      {"filename", "language", "code"},
	template.BlockDiff:      {"filename", "diff"},
	template.BlockDiagram:   {"mermaid"},
	template.BlockLinks:     {"title"},
	template.BlockChoices:   {"title", "text", "pros", "cons"},
}

// blockText adds the words of a block's value to out: every string of plain
// text, a list or a block it doesn't know, as in data stored without a view.
func blockText(block template.Block, v any, out []string) []string {
	switch block {
	case template.BlockImage, template.BlockVideo, template.BlockFile, template.BlockWebpage:
		return out
	case template.BlockChart:
		return chartText(v, out)
	}
	fields, ok := blockFields[block]
	if !ok {
		return texts(v, out)
	}
	items, ok := v.([]any)
	if !ok {
		items = []any{v}
	}
	for _, it := range items {
		m, _ := it.(map[string]any)
		for _, f := range fields {
			out = cells(m[f], out)
		}
	}
	return out
}

// cells adds the strings and numbers of a value or of (nested) lists.
func cells(v any, out []string) []string {
	switch x := v.(type) {
	case string:
		return append(out, x)
	case json.Number:
		return append(out, number(x))
	case []any:
		for _, e := range x {
			out = cells(e, out)
		}
	}
	return out
}

// number is a number as it may be typed: plain, and with the commas the apps
// draw in a whole one.
func number(n json.Number) string {
	f, err := n.Float64()
	if err != nil || math.Abs(f) >= 1e15 {
		return n.String()
	}
	plain := strconv.FormatFloat(math.Abs(f), 'f', -1, 64)
	if f != math.Trunc(f) || len(plain) <= 3 {
		return plain
	}
	grouped := ""
	rest := plain
	for ; len(rest) > 3; rest = rest[:len(rest)-3] {
		grouped = "," + rest[len(rest)-3:] + grouped
	}
	return plain + " " + rest + grouped
}

// chartRules are the parts of a Vega-Lite chart with nothing drawn as words.
var chartRules = map[string]bool{"config": true, "params": true, "resolve": true, "scale": true, "scales": true,
	"signals": true, "sort": true, "transform": true, "usermeta": true}

// chartText adds a chart's words: the strings in its data, its titles, the
// text it writes, and the field that names an axis or legend without a title.
func chartText(v any, out []string) []string {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			out = chartText(e, out)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch {
			case chartRules[k]:
			case k == "data" || k == "datasets":
				out = dataText(x[k], out)
			case k == "title" || k == "subtitle" || k == "text":
				out = cells(x[k], out)
				out = chartText(x[k], out)
			case k == "field":
				if !titled(x) {
					out = cells(x[k], out)
				}
			default:
				out = chartText(x[k], out)
			}
		}
	}
	return out
}

// titled says whether a chart's channel sets its title, or hides it.
func titled(channel map[string]any) bool {
	if _, ok := channel["title"]; ok {
		return true
	}
	for _, k := range []string{"axis", "header", "legend"} {
		guide, ok := channel[k].(map[string]any)
		if _, set := guide["title"]; ok && set {
			return true
		}
	}
	return false
}

// dataText adds the strings in a chart's data, not its settings: the rows
// are under "values", or under a name in "datasets".
func dataText(v any, out []string) []string {
	switch x := v.(type) {
	case []any: // rows of a named dataset, or a Vega chart's list of data
		for _, e := range x {
			if m, ok := e.(map[string]any); ok && m["values"] != nil {
				out = texts(m["values"], out)
			} else {
				out = texts(e, out)
			}
		}
	case map[string]any:
		if rows, ok := x["values"]; ok {
			return texts(rows, out)
		}
		names := make([]string, 0, len(x))
		for k := range x {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			if rows, ok := x[k].([]any); ok {
				out = dataText(rows, out)
			}
		}
	}
	return out
}
