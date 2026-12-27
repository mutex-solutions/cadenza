package drawing

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// lacks names what the editor package can't open the shape without, or says
// "" for a shape it opens. It fills in other fields that are left out. One
// bad shape keeps the whole drawing shut, even one marked as deleted.
func lacks(e object) string {
	switch e["type"] {
	case "line", "arrow", "freedraw":
		if !pointList(e["points"]) {
			return "points, a list like [[0,0],[160,80]]"
		}
	}
	if e["type"] == "freedraw" && e["simulatePressure"] != true && !list(e["pressures"]) {
		return `"simulatePressure": true, or pressures with a number for each point`
	}
	for _, key := range []string{"groupIds", "boundElements", "boundElementIds"} {
		if v := e[key]; v != nil && !list(v) {
			return key + " as a list"
		}
	}
	if bound, _ := e["boundElements"].([]any); slices.ContainsFunc(bound, func(b any) bool { _, ok := b.(object); return !ok }) {
		return `boundElements like [{"id":"a1","type":"arrow"}]`
	}
	for _, key := range []string{"name", "originalText", "font"} {
		if _, words := e[key].(string); e[key] != nil && !words {
			return key + " as text"
		}
	}
	if !orderKey(e["index"]) {
		return `a valid index, such as "a1", or none`
	}
	return ""
}

// CheckShapes refuses a scene the editor can't open, and names the shape.
func (s Scene) CheckShapes() error {
	for i, e := range s.elements {
		if need := lacks(e); need != "" {
			return kernel.Invalid("shape %s (%s) can't be opened: it needs %s", shapeName(e, i), str(e["type"]), need)
		}
	}
	return nil
}

func shapeName(e object, i int) string {
	if id := []rune(str(e["id"])); len(id) > 0 {
		return strconv.Quote(string(id[:min(len(id), 40)]))
	}
	return strconv.Itoa(i + 1)
}

// Large scenes keep lists as raw JSON.
func list(v any) bool {
	switch v := v.(type) {
	case []any, []string, []object, [][2]float64:
		return true
	case json.RawMessage:
		return bytes.HasPrefix(v, []byte("["))
	}
	return false
}

func pointList(v any) bool {
	switch v := v.(type) {
	case [][2]float64:
		return true
	case []any:
		for _, p := range v {
			at, _ := p.([]any)
			if len(at) < 2 {
				return false
			}
			for _, n := range at[:2] {
				if _, ok := n.(float64); !ok {
					return false
				}
			}
		}
		return true
	case json.RawMessage:
		var points [][]float64
		if json.Unmarshal(v, &points) != nil || points == nil {
			return false
		}
		for _, p := range points {
			if len(p) < 2 {
				return false
			}
		}
		return true
	}
	return false
}

// orderKey says whether the editor can sort by a shape's index: a letter that
// gives the length of the first part, that part, and a rest not ending in 0.
func orderKey(v any) bool {
	key, ok := v.(string)
	if key == "" {
		return ok || v == nil
	}
	n := 0
	switch head := key[0]; {
	case head >= 'a' && head <= 'z':
		n = int(head-'a') + 2
	case head >= 'A' && head <= 'Z':
		n = int('Z'-head) + 2
	default:
		return false
	}
	return len(key) >= n && !strings.HasSuffix(key[n:], "0") && key != "A"+strings.Repeat("0", 26)
}

// mend writes what a shape left out and the editor has no default for: two
// points and a place for a line, a size for a text. It leaves out deleted
// shapes that would keep the drawing shut.
func mend(els []object) []object {
	kept := els[:0:0]
	for _, e := range els {
		switch e["type"] {
		case "line", "arrow", "freedraw":
			if e["points"] == nil {
				e["points"] = [][2]float64{{0, 0}, {num(e["width"]), num(e["height"])}}
			}
			for _, key := range []string{"x", "y"} {
				if e[key] == nil {
					e[key] = 0.
				}
			}
			if e["type"] == "freedraw" && e["pressures"] == nil {
				e["simulatePressure"] = true
			}
		case "text":
			if e["fontSize"] == nil && e["font"] == nil {
				e["fontSize"] = 20.
				if e["lineHeight"] == nil {
					e["lineHeight"] = 1.25
				}
			}
		}
		if e["isDeleted"] != true || lacks(e) == "" {
			kept = append(kept, e)
		}
	}
	return kept
}
