package template

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ViewText is a View as plain text, for reading where nothing renders it:
// each slot's label, then the words in its value in order. Markdown stays
// as written; rendered HTML and file references are left out. Table rows, key
// numbers, checklist items and a chart's rows of data take one line each. In a view
// with pages each page starts with its title on a line of its own.
func ViewText(view json.RawMessage) string { return viewText(view, false) }

// ViewTextWithHTML adds each slot's rendered Markdown, if present, after its words.
func ViewTextWithHTML(view json.RawMessage) string { return viewText(view, true) }

// RenderedFields is the HTML of each Markdown field of a View, in order.
func RenderedFields(view json.RawMessage) []string {
	var v View
	if !bytes.Contains(view, []byte(`"html"`)) || v.read(view, true) != nil {
		return nil
	}
	var out []string
	for _, s := range v.Slots {
		mapMarkdown(s.Block, s.Value, func(field any) any {
			m, _ := field.(map[string]any)
			if rendered, _ := m["html"].(string); rendered != "" {
				out = append(out, rendered)
			}
			return field
		})
	}
	return out
}

func viewText(view json.RawMessage, html bool) string {
	var v View
	if v.read(view, true) != nil { // figures stay as they were posted
		return ""
	}
	var b strings.Builder
	title := map[string]string{} // by the first slot of each page
	for _, p := range v.Pages {
		if len(p.Slots) > 0 {
			title[p.Slots[0]] = p.Title
		}
	}
	cells := 0 // of all its charts' tables
	for _, s := range v.Slots {
		if t, ok := title[s.Name]; ok {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString("# " + t + "\n")
		}
		if len(v.Pages) > 0 {
			s.Label = s.Heading
		} else if serverName.MatchString(s.Name) {
			s.Label = s.title()
		}
		lines := slotLines(s, &cells)
		if html {
			mapMarkdown(s.Block, s.Value, func(field any) any {
				m, _ := field.(map[string]any)
				if rendered, _ := m["html"].(string); rendered != "" {
					lines = append(lines, rendered)
				}
				return field
			})
		}
		if len(lines) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		if s.Label != "" {
			b.WriteString(s.Label + "\n")
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	}
	return b.String()
}

// slotLines are the lines of one slot; cells counts the table cells the view's
// charts have so far.
func slotLines(s ViewSlot, cells *int) []string {
	var lines []string
	switch s.Block {
	case BlockWebpage:
		value, _ := s.Value.(map[string]any)
		file, _ := value["file"].(map[string]any)
		block, _ := file["block"].(map[string]any)
		fields, _ := block["data"].(map[string]any)
		if fields != nil {
			return blockLines(fields)
		}
		words(s.Value, &lines)
	case BlockTable:
		t, _ := s.Value.(map[string]any)
		rows, _ := t["rows"].([]any)
		for _, row := range append([]any{t["columns"]}, rows...) {
			if cells, _ := row.([]any); len(cells) > 0 {
				lines = append(lines, rowLine(cells))
			}
		}
	case BlockMetrics:
		items, _ := s.Value.([]any)
		for _, item := range items {
			m, _ := item.(map[string]any)
			lines = append(lines, metricLine(m))
		}
	case BlockChecklist:
		items, _ := s.Value.([]any)
		for _, item := range items {
			m, _ := item.(map[string]any)
			box := "[ ] "
			if m["done"] == true {
				box = "[x] "
			}
			lines = append(lines, box+oneLine(m["text"]))
		}
	case BlockChart:
		most := min(*cells+MaxChartCells, MaxChartsCells)
		chartLines(s.Value, &lines, cells, most)
	default:
		words(s.Value, &lines)
	}
	return lines
}

func rowLine(cells []any) string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = oneLine(c)
	}
	return strings.Join(out, " | ")
}

// metricLine is one key number, like "p95 latency: 120 ms (before 340 ms)".
func metricLine(m map[string]any) string {
	unit := oneLine(m["unit"])
	if unit != "" {
		unit = " " + unit
	}
	line := oneLine(m["label"]) + ": " + oneLine(m["value"]) + unit
	var change []string
	if before := oneLine(m["before"]); before != "" {
		change = append(change, "before "+before+unit)
	}
	if delta := oneLine(m["delta"]); delta != "" {
		change = append(change, "change "+delta)
	}
	if len(change) > 0 {
		line += " (" + strings.Join(change, ", ") + ")"
	}
	return line
}

// chartLines adds what a chart says in words: its titles, those of its axes
// too, and its data as a table. The rest is how to draw it. cells counts the
// table cells written so far, which may be most.
func chartLines(v any, lines *[]string, cells *int, most int) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			chartLines(e, lines, cells, most)
		}
	case map[string]any:
		for _, k := range []string{"title", "description"} {
			text := x[k]
			if m, ok := text.(map[string]any); ok {
				text = []any{m["text"], m["subtitle"]}
			}
			if s := oneLine(text); s != "" {
				*lines = append(*lines, s)
			}
		}
		for _, k := range sortedKeys(x) {
			switch k {
			case "title", "description":
			case "data":
				data, _ := x[k].(map[string]any)
				dataLines(data["values"], lines, cells, most)
			case "datasets":
				sets, _ := x[k].(map[string]any)
				for _, name := range sortedKeys(sets) {
					dataLines(sets[name], lines, cells, most)
				}
			default:
				chartLines(x[k], lines, cells, most)
			}
		}
	}
}

// MaxChartCells is the largest table a chart's data is written out as, as
// large as a table block may be. The rows of a larger one are written with the
// values they have, each with its name.
const MaxChartCells = MaxTableRows * MaxTableColumns

// MaxChartsCells is how many table cells the charts of one view, or of one
// page, get together: as many as four of the largest.
const MaxChartsCells = 4 * MaxChartCells

// dataLines adds a chart's data: the fields' names, then a line per row. Once
// the tables would pass most cells, a line per row with its names.
func dataLines(v any, lines *[]string, cells *int, most int) {
	rows, ok := v.([]any)
	if !ok {
		words(v, lines)
		return
	}
	fields := map[string]any{}
	for _, row := range rows {
		m, _ := row.(map[string]any)
		for k := range m {
			fields[k] = nil
		}
	}
	names := sortedKeys(fields)
	size := len(rows) * len(names)
	if size > most-*cells {
		for _, row := range rows {
			*lines = append(*lines, namedLine(row))
		}
		return
	}
	*cells += size
	if len(names) > 0 {
		*lines = append(*lines, strings.Join(names, " | "))
	}
	for _, row := range rows {
		m, ok := row.(map[string]any)
		if !ok {
			*lines = append(*lines, oneLine(row))
			continue
		}
		cells := make([]any, len(names))
		for i, name := range names {
			cells[i] = m[name]
		}
		*lines = append(*lines, rowLine(cells))
	}
}

// namedLine is a row as the values it has, like "week: May | signups: 120".
func namedLine(row any) string {
	m, ok := row.(map[string]any)
	if !ok {
		return oneLine(row)
	}
	parts := make([]string, 0, len(m))
	for _, name := range sortedKeys(m) {
		parts = append(parts, name+": "+oneLine(m[name]))
	}
	return strings.Join(parts, " | ")
}

// oneLine is a value's words on one line.
func oneLine(v any) string {
	var parts []string
	words(v, &parts)
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func words(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			*out = append(*out, x)
		}
	case json.Number:
		*out = append(*out, x.String())
	case bool:
		word := "no"
		if x {
			word = "yes"
		}
		*out = append(*out, word)
	case []any:
		for _, e := range x {
			words(e, out)
		}
	case map[string]any:
		for _, k := range sortedKeys(x) {
			if k != "html" && k != "file" {
				words(x[k], out)
			}
		}
	}
}

// CustomBlockText gives a reader without scripts the fields of a filled block,
// not the HTML file, its version or its picture references.
func CustomBlockText(data json.RawMessage) string {
	value, _ := decodeJSON(data)
	fields, _ := value.(map[string]any)
	return strings.Join(blockLines(fields), "\n")
}

func blockLines(fields map[string]any) []string {
	var lines []string
	for _, key := range sortedKeys(fields) {
		values, list := fields[key].([]any)
		if !list {
			values = []any{fields[key]}
		}
		for _, value := range values {
			if text := blockLine(value); text != "" {
				lines = append(lines, key+": "+text)
			}
		}
	}
	return lines
}

// A row contains fields (even ones named file or html), not rendered Markdown.
func blockLine(value any) string {
	m, ok := value.(map[string]any)
	if !ok {
		return oneLine(value)
	}
	if typ, ok := m["type"].(string); ok && strings.HasPrefix(typ, "image/") && m["sha256"] != nil {
		return oneLine(m["name"])
	}
	var parts []string
	for _, k := range sortedKeys(m) {
		if text := blockLine(m[k]); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " ")
}
