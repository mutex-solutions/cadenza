package drawing

import (
	"strings"
	"testing"
)

const labelled = `{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","x":10,"y":0,"width":200,"height":80,"boundElements":[{"id":"la","type":"text"}]},{"id":"la","type":"text","text":"Pay","containerId":"a"},{"id":"b","type":"ellipse","x":300,"y":0,"width":160,"height":80}]}`

func TestAnEditThatChangesNothingIsNoVersion(t *testing.T) {
	for name, set := range map[string][]object{
		"no changes":            nil,
		"the same place":        {{"id": "a", "x": 10.}, {"id": "b", "type": "ellipse"}},
		"the same label":        {{"id": "a", "text": "Pay"}},
		"no label where none":   {{"id": "b", "text": ""}},
		"a field it hasn't got": {{"id": "b", "link": nil}},
	} {
		if _, err := Apply([]byte(labelled), nil, set, nil); err == nil || !strings.Contains(err.Error(), "nothing to change") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for name, set := range map[string][]object{
		"a new place":      {{"id": "a", "x": 10.}, {"id": "b", "x": 301.}},
		"another label":    {{"id": "a", "text": "Paid"}},
		"a label's colour": {{"id": "la", "strokeColor": "#ff0000"}},
	} {
		if _, err := Apply([]byte(labelled), nil, set, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Apply([]byte(labelled), nil, []object{{"id": "zz"}}, nil); err == nil || strings.Contains(err.Error(), "nothing") {
		t.Errorf("an unknown shape: %v", err)
	}
}

func TestEmptyTextIsNoLabel(t *testing.T) {
	out, err := Apply([]byte(labelled), []object{{"id": "n", "type": "diamond", "text": ""}}, []object{{"id": "a", "text": ""}, {"id": "b", "x": 301., "text": ""}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := Count(out); n != 3 {
		t.Errorf("three shapes without a label count as %d:\n%s", n, out)
	}
	if strings.Contains(Short(out), "Pay") || Words(out) != "" {
		t.Errorf("the emptied label is still read: %s", Short(out))
	}
	// The next label is a new one.
	out, err = Apply(out, nil, []object{{"id": "a", "text": "Paid"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if Count(out) != 4 || Words(out) != "Paid" {
		t.Errorf("a label given again: %s", Short(out))
	}
}
