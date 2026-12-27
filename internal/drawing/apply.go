package drawing

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Apply keeps extension fields on existing shapes. Labels are separate, bound text elements.
func (s *Scene) Apply(add, set []object, remove []string) ([]byte, error) {
	els := s.elements
	if len(add)+len(set)+len(remove) > 5000 {
		return nil, kernel.Invalid("too many changes")
	}
	ids, labels, err := indexRemaining(els, remove)
	if err != nil {
		return nil, err
	}
	if len(add)+len(remove) == 0 && changesNothing(set, ids, labels) {
		return nil, kernel.Invalid("nothing to change: the drawing already looks like this, so no version was saved")
	}
	changed, placed := map[string]bool{}, map[string]bool{}
	els, err = addShapes(els, add, ids, changed, placed)
	if err != nil {
		return nil, err
	}
	moved := map[string]bool{}
	if err := updateShapes(set, ids, changedShapes{changed, placed, moved}); err != nil {
		return nil, err
	}
	followMoves(els, ids, labels, placed, moved)
	els, err = complete(els, ids, labels, changed)
	if err != nil {
		return nil, err
	}
	return s.write(mend(els))
}

// write checks the changed shapes and puts them into the file.
func (s *Scene) write(els []object) ([]byte, error) {
	if len(els) > MaxShapes {
		return nil, tooManyShapes(len(els))
	}
	seen := map[string]bool{}
	for i, e := range els {
		if err := checkElement(e, i, seen); err != nil {
			return nil, err
		}
	}
	s.doc["elements"] = els
	out, err := json.Marshal(s.doc)
	if err != nil {
		return nil, kernel.Invalid("invalid changes")
	}
	if len(out) > MaxScene {
		return nil, tooLarge("the changed drawing", len(out), MaxScene)
	}
	if _, err := withinBudget(out); err != nil {
		return nil, err
	}
	s.elements = els
	return out, nil
}

func addShapes(els, add []object, ids map[string]object, changed, placed map[string]bool) ([]object, error) {
	for i, a := range add {
		if err := checkFields(str(a["id"]), a, nil); err != nil {
			return nil, err
		}
		e := newShape(str(a["type"]))
		for k, v := range a {
			e[k] = v
		}
		id := str(e["id"])
		if err := newID(a, i, id, ids); err != nil {
			return nil, err
		}
		if !slices.Contains(shapeTypes, str(e["type"])) {
			return nil, unknownType(e, i)
		}
		ids[id] = e
		changed[id], placed[id] = true, true
		els = append(els, e)
	}
	return els, nil
}

func newShape(kind string) object {
	return object{"id": kernel.NewID("s"), "type": kind, "x": 0., "y": 0.,
		"width": 160., "height": 80., "angle": 0., "strokeColor": "#1e1e1e", "backgroundColor": "transparent",
		"strokeWidth": 2, "strokeStyle": "solid", "fillStyle": "solid", "opacity": 100, "roughness": 1,
		"version": 1., "groupIds": []string{}, "isDeleted": false, "locked": false}
}

func sizeText(e object, s string) {
	e["text"], e["originalText"] = s, s
	for key, v := range (object{"fontSize": 20., "fontFamily": 6., "lineHeight": 1.25, "textAlign": "center", "verticalAlign": "middle"}) {
		if e[key] == nil {
			e[key] = v
		}
	}
	size := num(e["fontSize"])
	longest, lines := 0, 0
	for line := range strings.SplitSeq(s, "\n") {
		longest = max(longest, utf8.RuneCountInString(strings.TrimSuffix(line, "\r")))
		lines++
	}
	e["width"], e["height"] = float64(longest)*size*0.55, float64(lines)*size*num(e["lineHeight"])
}

func bind(e, child object) {
	a, _ := e["boundElements"].([]any)
	e["boundElements"] = append(a, object{"id": child["id"], "type": child["type"]})
}

func complete(els []object, ids, labels map[string]object, changed map[string]bool) ([]object, error) {
	for _, e := range els {
		if !changed[str(e["id"])] || e["isDeleted"] == true {
			continue
		}
		if e["type"] == "arrow" && (e["from"] != nil || e["to"] != nil) {
			if err := connect(e, ids); err != nil {
				return nil, err
			}
		}
		text, ok := e["text"].(string)
		if !ok {
			continue
		}
		if e["type"] == "text" {
			if e["originalText"] == nil {
				sizeText(e, text)
			}
			continue
		}
		id := str(e["id"])
		label := labels[id]
		if text == "" {
			if label != nil {
				dropLabel(e, label)
				delete(labels, id)
			}
			delete(e, "text")
			continue
		}
		if label == nil {
			label = newShape("text")
			label["containerId"] = id
			bind(e, label)
			els = append(els, label)
		}
		sizeText(label, text)
		centerLabel(e, label)
		delete(e, "text")
	}
	return els, nil
}

func indexRemaining(els []object, remove []string) (map[string]object, map[string]object, error) {
	ids := map[string]object{}
	labels := map[string]object{}
	for _, e := range els {
		if e["isDeleted"] == true {
			continue
		}
		ids[str(e["id"])] = e
		if e["type"] == "text" {
			labels[str(e["containerId"])] = e
		}
	}
	removed := map[string]bool{}
	for _, id := range remove {
		if id == "" || ids[id] == nil {
			return nil, nil, notThere("remove", id, ids)
		}
		removed[id] = true
		ids[id]["isDeleted"] = true
		if labels[id] != nil {
			labels[id]["isDeleted"] = true
			if labelID := str(labels[id]["id"]); labelID != "" {
				removed[labelID] = true
			}
		}
		delete(ids, id)
	}
	if len(remove) > 0 {
		for _, e := range els {
			for _, key := range []string{"startBinding", "endBinding"} {
				binding, _ := e[key].(object)
				if id := str(binding["elementId"]); removed[id] {
					e[key] = nil
				}
			}
		}
	}
	return ids, labels, nil
}

// changedShapes are the shapes named in an edit: every changed one, those
// whose own place or path it gave, and those of them others have to follow.
type changedShapes struct {
	changed, placed, moved map[string]bool
}

func updateShapes(set []object, ids map[string]object, of changedShapes) error {
	for _, a := range set {
		id := str(a["id"])
		e := ids[id]
		if id == "" || e == nil {
			return notThere("set", id, ids)
		}
		if err := checkFields(id, a, e); err != nil {
			return err
		}
		for k, v := range a {
			switch k {
			case "x", "y", "width", "height", "angle":
				of.moved[id], of.placed[id] = true, true
			case "points", "startBinding", "endBinding", "elbowed", "fixedSegments", "from", "to", "containerId":
				of.placed[id] = true
			}
			e[k] = v
		}
		of.changed[id] = true
		e["version"] = num(e["version"]) + 1
		if text, ok := a["text"].(string); ok && e["type"] == "text" {
			sizeText(e, text)
			for _, key := range []string{"width", "height"} {
				if v, supplied := a[key]; supplied {
					e[key] = v
				}
			}
		}
	}
	return nil
}

func centerLabel(e, label object) {
	label["x"] = num(e["x"]) + (num(e["width"])-num(label["width"]))/2
	label["y"] = num(e["y"]) + (num(e["height"])-num(label["height"]))/2
}
