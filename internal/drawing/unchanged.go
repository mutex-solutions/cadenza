package drawing

import (
	"bytes"
	"encoding/json"
)

// changesNothing says whether every field in set already has its value. An
// edit like that makes no version. A shape or a field it doesn't know is for
// updateShapes to refuse.
func changesNothing(set []object, ids, labels map[string]object) bool {
	for _, a := range set {
		id := str(a["id"])
		e := ids[id]
		if e == nil || checkFields(id, a, e) != nil {
			return false
		}
		for k, v := range a {
			old := e[k]
			if text, ok := v.(string); ok && k == "text" && e["type"] != "text" {
				if text != str(labels[id]["text"]) {
					return false
				}
				continue
			}
			if !sameValue(old, v) {
				return false
			}
		}
	}
	return true
}

func sameValue(a, b any) bool {
	x, err := json.Marshal(a)
	if err != nil {
		return false
	}
	y, err := json.Marshal(b)
	return err == nil && bytes.Equal(x, y)
}

// dropLabel takes the label off a shape whose text was emptied, as remove does.
func dropLabel(e, label object) {
	id := str(label["id"])
	label["isDeleted"] = true
	bound, _ := e["boundElements"].([]any)
	kept := make([]any, 0, len(bound))
	for _, b := range bound {
		if o, _ := b.(object); str(o["id"]) != id {
			kept = append(kept, b)
		}
	}
	e["boundElements"] = kept
}
