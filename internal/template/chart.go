package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The names Vega-Lite 6 knows, from its schema (vega-lite-schema.json).
var (
	chartFields = []string{
		"$schema", "align", "autosize", "background", "bounds", "center", "columns", "concat", "config", "data", "datasets",
		"description", "encoding", "facet", "hconcat", "height", "layer", "mark", "name", "padding", "params", "projection", "repeat",
		"resolve", "spacing", "spec", "title", "transform", "usermeta", "vconcat", "view", "width",
	}
	chartChannels = []string{
		"angle", "color", "column", "description", "detail", "facet", "fill", "fillOpacity", "href", "key", "latitude", "latitude2",
		"longitude", "longitude2", "opacity", "order", "radius", "radius2", "row", "shape", "size", "stroke", "strokeDash",
		"strokeOpacity", "strokeWidth", "text", "theta", "theta2", "time", "tooltip", "url", "x", "x2", "xError", "xError2", "xOffset",
		"y", "y2", "yError", "yError2", "yOffset",
	}
	chartMarks = []string{
		"arc", "area", "bar", "boxplot", "circle", "errorband", "errorbar", "geoshape", "image", "line", "point", "rect", "rule",
		"square", "text", "tick", "trail",
	}
	// placedMarks show nothing useful until a field says where they go.
	placedMarks = []string{"arc", "area", "bar", "circle", "line", "point", "square", "tick", "trail"}
)

const (
	chartDataFix     = `put the rows in the chart: "data": {"values": [{"x": "a", "y": 1}]}`
	chartRowsFix     = "make fewer: a larger step, or fewer steps"
	chartEncodingFix = `say which field goes where: "encoding": {"x": {"field": "x"}, "y": {"field": "y", "type": "quantitative"}}`
)

// maxMadeRows is how many rows a chart may make itself, beyond those it brings.
// The viewer draws none that makes more (MAX_MADE_ROWS in the viewer's
// chart-rows.ts).
const maxMadeRows = 100_000

// chartView is a view of a chart with what it has from the views around it.
type chartView struct {
	spec    map[string]any
	data    bool     // there is data, here or around it
	fields  []string // the names in the rows; nil when they can't be known
	encoded bool
	sets    map[string]any // datasets by name
}

// chartMistakes finds what keeps a Vega-Lite chart from showing its data.
func chartMistakes(spec map[string]any) []mistake {
	if schema := text(spec["$schema"]); spec["marks"] != nil || strings.Contains(schema, "/vega/") {
		return nil // a Vega chart, which has other fields
	}
	sets, _ := spec["datasets"].(map[string]any)
	var out []mistake
	for _, m := range (chartView{spec: spec, sets: sets}).mistakes() {
		if !slices.Contains(out, m) { // the views of one chart often share theirs
			out = append(out, m)
		}
	}
	return out
}

func (v chartView) mistakes() []mistake {
	out := unknownNames(v.spec, chartFields, "a chart has no field")
	out = append(out, v.readData()...)
	out = append(out, madeRows(v.spec)...)
	if v.spec["transform"] != nil {
		v.fields = nil // a transform can make new ones
	}
	encoding, _ := v.spec["encoding"].(map[string]any)
	out = append(out, unknownNames(encoding, chartChannels, `"encoding" has no`)...)
	out = append(out, v.missingFields(encoding)...)
	v.encoded = v.encoded || len(encoding) > 0
	inner, composed := innerViews(v.spec)
	if !composed {
		return append(out, v.markMistakes()...)
	}
	for _, spec := range inner {
		next := v
		next.spec = spec
		out = append(out, next.mistakes()...)
	}
	return out
}

// innerViews are the views a chart is composed of, if it is.
func innerViews(spec map[string]any) (views []map[string]any, composed bool) {
	for _, key := range []string{"layer", "concat", "hconcat", "vconcat"} {
		list, ok := spec[key].([]any)
		if !ok {
			continue
		}
		composed = true
		for _, one := range list {
			if m, ok := one.(map[string]any); ok {
				views = append(views, m)
			}
		}
	}
	if m, ok := spec["spec"].(map[string]any); ok {
		return append(views, m), true
	}
	return views, composed
}

// readData looks at the view's own data and keeps what is known of it.
func (v *chartView) readData() []mistake {
	_, composed := innerViews(v.spec)
	raw, given := v.spec["data"]
	if !given {
		if v.data || composed {
			return nil
		}
		return []mistake{{what: "the chart has no data", fix: chartDataFix}}
	}
	v.data, v.fields = true, nil
	data, ok := raw.(map[string]any)
	if !ok {
		return []mistake{{what: `"data" is not an object`, fix: chartDataFix}}
	}
	return v.readRows(data)
}

// readRows looks at the rows that data has or names.
func (v *chartView) readRows(data map[string]any) []mistake {
	switch {
	case data["url"] != nil:
		return []mistake{{what: `"data" has a "url", and a chart loads nothing from the network`, fix: chartDataFix}}
	case data["values"] == nil && (data["sequence"] != nil || data["sphere"] != nil || data["graticule"] != nil):
		return nil
	}
	rows := data["values"]
	if name := text(data["name"]); rows == nil && name != "" {
		if rows = v.sets[name]; rows == nil {
			return []mistake{{what: fmt.Sprintf(`"datasets" has no %q, which "data" names`, shown(name)), fix: chartDataFix}}
		}
	}
	list, isList := rows.([]any)
	if rows == nil || rows == "" || isList && len(list) == 0 {
		return []mistake{{what: "the chart has no data", fix: chartDataFix}}
	}
	if data["format"] == nil {
		v.fields = rowFields(list)
	}
	return nil
}

// madeRows finds a sequence or a density that makes more rows than are drawn.
func madeRows(spec map[string]any) []mistake {
	var out []mistake
	most := func(what string, rows float64) {
		if rows > maxMadeRows {
			out = append(out, mistake{what: fmt.Sprintf("%s makes %.0f rows, and a chart that makes more than %d is not drawn", what, rows, maxMadeRows), fix: chartRowsFix})
		}
	}
	data, _ := spec["data"].(map[string]any)
	if seq, ok := data["sequence"].(map[string]any); ok && data["values"] == nil {
		start, _ := seq["start"].(float64)
		stop, _ := seq["stop"].(float64)
		step, _ := seq["step"].(float64)
		if step == 0 {
			step = 1
		}
		most(`"data"`, math.Ceil((stop-start)/step))
	}
	transforms, _ := spec["transform"].([]any)
	for _, one := range transforms {
		if t, _ := one.(map[string]any); t["density"] != nil {
			steps, _ := t["steps"].(float64)
			most("a density", steps+1) // a row at each end of every step
		}
	}
	return out
}

// rowFields are the names the rows have, or nil when a row is no object.
func rowFields(rows []any) []string {
	seen := map[string]any{}
	for _, r := range rows {
		m, ok := r.(map[string]any)
		if !ok {
			return nil
		}
		for k := range m {
			seen[k] = true
		}
	}
	return sortedKeys(seen)
}

// missingFields finds the channels that show a field no row has.
func (v chartView) missingFields(encoding map[string]any) []mistake {
	if len(v.fields) == 0 {
		return nil
	}
	var out []mistake
	for _, channel := range sortedKeys(encoding) {
		def, _ := encoding[channel].(map[string]any)
		field := text(def["field"])
		if field == "" || strings.ContainsAny(field, `.[]\`) || slices.Contains(v.fields, field) {
			continue
		}
		names := v.fields[:min(len(v.fields), maxProblems)]
		out = append(out, mistake{what: fmt.Sprintf("%q shows the field %q, which no row of the data has", channel, shown(field)),
			fix: "use one of: " + shown(strings.Join(names, ", "))})
	}
	return out
}

func (v chartView) markMistakes() []mistake {
	mark := text(v.spec["mark"])
	if def, ok := v.spec["mark"].(map[string]any); ok {
		mark = text(def["type"])
	}
	switch {
	case mark == "":
		return []mistake{{what: "the chart has no mark", fix: `add "mark": "bar", or line, point, area`}}
	case !slices.Contains(chartMarks, mark):
		return []mistake{{what: fmt.Sprintf("there is no mark %q", shown(mark)), fix: nearOr(mark, chartMarks, "use one of: "+strings.Join(chartMarks, ", "))}}
	case !v.encoded && slices.Contains(placedMarks, mark):
		return []mistake{{what: `the chart has no "encoding"`, fix: chartEncodingFix}}
	}
	return nil
}

func unknownNames(m map[string]any, known []string, what string) []mistake {
	var out []mistake
	for _, key := range sortedKeys(m) {
		if !slices.Contains(known, key) {
			out = append(out, mistake{what: fmt.Sprintf("%s %q", what, shown(key)), fix: nearOr(key, known, "leave it out, or use a name Vega-Lite has")})
		}
	}
	return out
}

// nearOr asks about the word name was most likely meant to be.
func nearOr(name string, words []string, or string) string {
	for _, w := range words {
		if strings.EqualFold(name, w) {
			return fmt.Sprintf("did you mean %q?", w)
		}
	}
	if len(name) <= 40 {
		if near := kernel.Nearest(name, words); near != "" {
			return fmt.Sprintf("did you mean %q?", near)
		}
	}
	return or
}
