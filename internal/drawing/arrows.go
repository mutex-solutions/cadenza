package drawing

import (
	"encoding/json"
	"math"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const arrowGap = 6.

func connect(e object, ids map[string]object) error {
	from, to := str(e["from"]), str(e["to"])
	a, b := ids[from], ids[to]
	if from == "" || to == "" || a == nil || b == nil {
		return kernel.Invalid("an arrow needs two known shapes")
	}
	delete(e, "from")
	delete(e, "to")
	bind(a, e)
	bind(b, e)
	e["startBinding"] = object{"elementId": from, "focus": 0., "gap": arrowGap}
	e["endBinding"] = object{"elementId": to, "focus": 0., "gap": arrowGap}
	e["endArrowhead"] = "arrow"
	route(e, a, b)
	return nil
}

func center(e object) (float64, float64) {
	return num(e["x"]) + num(e["width"])/2, num(e["y"]) + num(e["height"])/2
}

// Distance from the centre to the outline along a unit ray. In local
// half-widths and half-heights the three outlines are unit norm contours.
func radius(e object, ux, uy float64) float64 {
	w, h := math.Abs(num(e["width"]))/2, math.Abs(num(e["height"]))/2
	if w == 0 || h == 0 {
		return 0
	}
	s, c := math.Sincos(num(e["angle"]))
	x, y := math.Abs(c*ux+s*uy)/w, math.Abs(c*uy-s*ux)/h
	switch e["type"] {
	case "ellipse":
		return 1 / math.Hypot(x, y)
	case "diamond":
		return 1 / (x + y)
	default:
		return 1 / max(x, y)
	}
}

func route(e, a, b object) {
	x, y := center(a)
	tx, ty := center(b)
	dx, dy := tx-x, ty-y
	d := math.Hypot(dx, dy)
	if d > 0 {
		ux, uy := dx/d, dy/d
		start, end := radius(a, ux, uy)+arrowGap, radius(b, ux, uy)+arrowGap
		if length := d - start - end; length > 0 {
			e["x"], e["y"] = x+ux*start, y+uy*start
			e["width"], e["height"] = math.Abs(ux*length), math.Abs(uy*length)
			e["points"] = [][2]float64{{0, 0}, {ux * length, uy * length}}
			return
		}
	}
	// No space between facing edges. Leave vertically and approach
	// horizontally around an outside corner, even for coincident centres.
	sy, sx := -math.Copysign(1, dy), math.Copysign(1, dx)
	y += sy * (radius(a, 0, 1) + arrowGap)
	tx += sx * (radius(b, 1, 0) + arrowGap)
	dx, dy = tx-x, ty-y
	bend := sy * 4 * arrowGap
	outside := dx + sx*4*arrowGap
	e["x"], e["y"] = x, y
	e["width"], e["height"] = math.Abs(outside), math.Abs(dy-bend)
	e["points"] = [][2]float64{{0, 0}, {0, bend}, {outside, bend}, {outside, dy}, {dx, dy}}
}

// followMoves takes arrows and labels along with the shapes that moved, except
// those the same edit placed itself. A new colour or text places nothing.
func followMoves(els []object, ids, labels map[string]object, placed, moved map[string]bool) {
	if len(moved) == 0 {
		return
	}
	for id := range moved {
		if label := labels[id]; label != nil && !placed[str(label["id"])] {
			centerLabel(ids[id], label)
		}
	}
	for _, e := range els {
		if e["type"] != "arrow" || e["isDeleted"] == true || placed[str(e["id"])] {
			continue
		}
		start, _ := e["startBinding"].(object)
		end, _ := e["endBinding"].(object)
		from, to := str(start["elementId"]), str(end["elementId"])
		if (!moved[from] && !moved[to]) || ids[from] == nil || ids[to] == nil {
			continue
		}
		if !simpleArrow(e, start, end) {
			continue
		}
		route(e, ids[from], ids[to])
		start["gap"], end["gap"] = arrowGap, arrowGap
		e["version"] = num(e["version"]) + 1
	}
}

// Leave hand-routed arrows and fixed anchors alone. Older CLI arrows
// used a one-unit binding gap and two centre points.
func simpleArrow(e, start, end object) bool {
	if e["elbowed"] == true || num(e["angle"]) != 0 {
		return false
	}
	for _, b := range []object{start, end} {
		if b["fixedPoint"] != nil || num(b["focus"]) != 0 || (num(b["gap"]) != arrowGap && num(b["gap"]) != 1) {
			return false
		}
	}
	switch p := e["points"].(type) {
	case nil: // from before points were checked: a straight one
		return true
	case [][2]float64:
		return true
	case json.RawMessage:
		var points []any
		return len(p) < 512 && json.Unmarshal(p, &points) == nil && simplePoints(points)
	case []any:
		return simplePoints(p)
	}
	return false
}

func simplePoints(p []any) bool {
	if len(p) != 5 {
		return len(p) == 2
	}
	bend, _ := p[1].([]any)
	return len(bend) == 2 && num(bend[0]) == 0 && math.Abs(num(bend[1])) == 4*arrowGap
}
