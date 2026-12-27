package drawing

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The docs promise that a shape needs only its id and type.
func TestAShapeWithOnlyIDAndTypeOpens(t *testing.T) {
	for _, kind := range []string{"rectangle", "diamond", "ellipse", "text", "line", "arrow", "freedraw", "frame", "magicframe"} {
		out, err := Apply([]byte(scene), []object{{"id": "n1", "type": kind}}, nil, nil)
		if err == nil {
			err = Check(out, nil)
		}
		if err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		_, els, err := parse(out)
		if err != nil {
			t.Fatal(err)
		}
		e := els[len(els)-1]
		if kind != "line" && kind != "arrow" && kind != "freedraw" {
			continue
		}
		if got := fmt.Sprint(e["points"]); got != "[[0 0] [160 80]]" {
			t.Errorf("%s runs %v, want the docs' 160×80", kind, got)
		}
		if kind == "freedraw" && e["simulatePressure"] != true {
			t.Error("a freehand line has no pressure")
		}
	}
	out, err := Apply([]byte(scene), []object{{"id": "n1", "type": "line", "y": 150., "width": 300., "height": 0.}}, nil, nil)
	if err != nil || !strings.Contains(string(out), `"points":[[0,0],[300,0]]`) {
		t.Errorf("a line of its own size: %v %s", err, out)
	}
}

// What kept a whole drawing shut in the editor, found by trying each field.
var shut = map[string]string{
	"line, no points":          `{"id":"l1","type":"line","x":0,"y":0}`,
	"arrow, no points":         `{"id":"l1","type":"arrow","x":0,"y":0}`,
	"freehand, no points":      `{"id":"l1","type":"freedraw","x":0,"y":0,"simulatePressure":true}`,
	"freehand, no pressures":   `{"id":"l1","type":"freedraw","x":0,"y":0,"points":[[0,0],[1,1]]}`,
	"points: null":             `{"id":"l1","type":"line","x":0,"y":0,"points":null}`,
	"points: a thing":          `{"id":"l1","type":"arrow","x":0,"y":0,"points":{}}`,
	"points: words":            `{"id":"l1","type":"arrow","x":0,"y":0,"points":"0,0"}`,
	"points: a null":           `{"id":"l1","type":"line","x":0,"y":0,"points":[null,[0,0]]}`,
	"points: one number":       `{"id":"l1","type":"line","x":0,"y":0,"points":[[0],[1]]}`,
	"points: words inside":     `{"id":"l1","type":"line","x":0,"y":0,"points":[["a","b"],[0,0]]}`,
	"old bindings: words":      `{"id":"l1","type":"rectangle","boundElementIds":"x"}`,
	"bindings: words":          `{"id":"l1","type":"rectangle","boundElements":"x"}`,
	"groups: a number":         `{"id":"l1","type":"rectangle","groupIds":5}`,
	"bindings: a null":         `{"id":"l1","type":"rectangle","boundElements":[null]}`,
	"name: a number":           `{"id":"l1","type":"frame","name":5}`,
	"original text: a thing":   `{"id":"l1","type":"text","text":"Quay","originalText":{}}`,
	"font: a number":           `{"id":"l1","type":"text","text":"Quay","font":5}`,
	"index: no key":            `{"id":"l1","type":"rectangle","index":"first"}`,
	"index: a number":          `{"id":"l1","type":"rectangle","index":1}`,
	"index: too short":         `{"id":"l1","type":"rectangle","index":"b1"}`,
	"index: a zero at the end": `{"id":"l1","type":"rectangle","index":"a10"}`,
}

func TestAShapeTheEditorCannotOpenIsRefusedByName(t *testing.T) {
	big := `,"x":[` + strings.Repeat("0,", 180_000) + `0]` // stays raw JSON
	for name, shape := range shut {
		for _, e := range []string{shape, strings.TrimSuffix(shape, "}") + `,"isDeleted":true}`} {
			for _, more := range []string{"", big} {
				doc := `{"type":"excalidraw","elements":[{"id":"ok","type":"ellipse"},` + e + `]` + more + `}`
				if err := Check([]byte(doc), nil); err == nil || !strings.Contains(err.Error(), `"l1"`) {
					t.Errorf("%s (deleted %t, large %t): %v", name, e != shape, more != "", err)
				}
				// It is still read: what is stored already stays readable and can be repaired.
				if _, err := Read([]byte(doc)); err != nil {
					t.Errorf("%s: a stored drawing is not read: %v", name, err)
				}
			}
		}
	}
	if err := Check([]byte(`{"type":"excalidraw","elements":[{"type":"ellipse"},{"type":"line"}]}`), nil); err == nil || !strings.Contains(err.Error(), "shape 2 (line)") {
		t.Errorf("a shape without id: %v", err)
	}
}

func TestShapesTheEditorOpensAreTaken(t *testing.T) {
	for _, e := range []string{
		`{"id":"a","type":"line","x":0,"y":0,"points":[]}`,
		`{"id":"a","type":"arrow","x":0,"y":0,"points":[[0,0],[1.5,-2]],"groupIds":[],"boundElements":null}`,
		`{"id":"a","type":"freedraw","x":0,"y":0,"points":[[0,0],[1,1]],"pressures":[0.5,0.5]}`,
		`{"id":"a","type":"freedraw","x":0,"y":0,"points":[[0,0,0.5],[1,1,0.5]],"simulatePressure":true}`,
		`{"id":"a","type":"rectangle","index":"a0"}`, `{"id":"a","type":"rectangle","index":"Zz"}`,
		`{"id":"a","type":"rectangle","index":"b0A1V"}`, `{"id":"a","type":"rectangle","index":null}`,
		`{"id":"a","type":"text"}`,
		`{"id":"a","type":"text","text":"Quay","fontSize":20}`, `{"id":"a","type":"text","text":"Quay","font":"16px Virgil"}`,
		`{"id":"a","type":"text","text":"Quay","isDeleted":true}`, `{"id":"a","type":"line","points":[[0,0],[1,1]],"isDeleted":true}`, `{"id":"a","type":"frame","plugin":{"n":[null]}}`,
	} {
		if err := Check([]byte(`{"type":"excalidraw","elements":[`+e+`]}`), nil); err != nil {
			t.Errorf("%s: %v", e, err)
		}
	}
}

// Agents send these, and older boards drew them at "not a number". They are
// taken as before; an edit writes the place and the size in.
func TestAnEditWritesAMissingPlaceAndTextSize(t *testing.T) {
	stored := []byte(`{"type":"excalidraw","elements":[{"id":"ok","type":"ellipse","x":0},
		{"id":"l","type":"line","points":[[0,0],[9,9]]},{"id":"t","type":"text","text":"Quay"},{"id":"o","type":"text","text":"Quay","font":"16px Virgil"}]}`)
	if err := Check(stored, nil); err != nil {
		t.Fatal(err)
	}
	out, err := Apply(stored, nil, []object{{"id": "ok", "x": 5.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if l := els[1]; l["x"] != 0. || l["y"] != 0. {
		t.Errorf("the line is at %v,%v", l["x"], l["y"])
	}
	if x := els[2]; x["fontSize"] != 20. || x["lineHeight"] != 1.25 {
		t.Errorf("the text has size %v and line height %v", x["fontSize"], x["lineHeight"])
	}
	if els[3]["fontSize"] != nil {
		t.Error("an old file's own font got a second size")
	}
}

// v0.3.13 stored these. Any edit repairs what has an obvious repair, and
// removing the shape helps with the rest.
func TestAnEditRepairsAStoredBrokenDrawing(t *testing.T) {
	for name, shape := range shut {
		stored := []byte(`{"type":"excalidraw","elements":[{"id":"ok","type":"ellipse","x":0},` + shape + `]}`)
		out, err := Apply(stored, nil, nil, []string{"l1"})
		if err == nil {
			err = Check(out, nil)
		}
		if err != nil {
			t.Errorf("%s: removed, still refused: %v", name, err)
		}
	}
	for _, name := range []string{"line, no points", "arrow, no points", "freehand, no points", "freehand, no pressures", "points: null"} {
		out, err := Apply([]byte(`{"type":"excalidraw","elements":[{"id":"ok","type":"ellipse","x":0},`+shut[name]+`]}`), nil, []object{{"id": "ok", "x": 5.}}, nil)
		if err == nil {
			err = Check(out, nil)
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPointListsReadTheSameInLargeScenes(t *testing.T) {
	for _, raw := range []string{`[]`, `[[0,0]]`, `[[1,2],[3]]`, `null`, `{}`, `5`, `"x"`, `[["a",1]]`, `[[1,2,3]]`} {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		if small, large := pointList(v), pointList(json.RawMessage(slices.Clone([]byte(raw)))); small != large {
			t.Errorf("%s: %t in a small scene, %t in a large one", raw, small, large)
		}
	}
}
