package drawing

import (
	"strings"
	"testing"
)

// v0.3.13 stored lines without points. Repairing one is no change by itself,
// and what an edit wrote is not a change a second time.
func TestARepairAloneIsNoVersion(t *testing.T) {
	stored := []byte(`{"type":"excalidraw","elements":[{"id":"ok","type":"ellipse","x":0},{"id":"l1","type":"line","width":160,"height":80}]}`)
	nothing := func(name string, scene []byte, set object) {
		t.Helper()
		if _, err := Apply(scene, nil, []object{set}, nil); err == nil || !strings.Contains(err.Error(), "nothing to change") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	nothing("the same place beside a broken line", stored, object{"id": "ok", "x": 0.})
	move := object{"id": "ok", "x": 5.}
	out, err := Apply(stored, nil, []object{move}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(out, nil); err != nil {
		t.Errorf("not repaired: %v", err)
	}
	nothing("the same edit again after the repair", out, move)
	nothing("the points the repair wrote", out, object{"id": "l1", "points": []any{[]any{0., 0.}, []any{160., 80.}}})
}

func TestAMisspelledFieldBesideAMissingOne(t *testing.T) {
	scene := []byte(`{"type":"excalidraw","elements":[{"id":"a1","type":"rectangle","x":10,"y":0}]}`)
	line := []any{[]any{0., 0.}, []any{9., 9.}}
	for name, tc := range map[string]struct {
		add, set []object
		want     string
	}{
		"in one shape":           {[]object{{"id": "l1", "type": "line", "pionts": line}}, nil, "pionts"},
		"in two shapes":          {[]object{{"id": "l1", "type": "line"}, {"id": "b1", "type": "ellipse", "widht": 9.}}, nil, "widht"},
		"in an add and a set":    {[]object{{"id": "l1", "type": "line"}}, []object{{"id": "a1", "widht": 9.}}, "widht"},
		"with nothing else said": {nil, []object{{"id": "a1", "x": 10., "widht": nil}}, "widht"},
	} {
		if _, err := Apply(scene, tc.add, tc.set, nil); err == nil || !strings.Contains(err.Error(), `no field "`+tc.want+`"`) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAnArrowWithoutPointsFollowsItsShape(t *testing.T) {
	stored := []byte(`{"type":"excalidraw","elements":[
		{"id":"a","type":"rectangle","x":0,"y":0,"width":100,"height":80},{"id":"b","type":"rectangle","x":300,"y":0,"width":100,"height":80},
		{"id":"r","type":"arrow","x":106,"y":40,"width":188,"height":0,"startBinding":{"elementId":"a","focus":0,"gap":6},"endBinding":{"elementId":"b","focus":0,"gap":6}}]}`)
	out, err := Apply(stored, nil, []object{{"id": "b", "x": 600.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if els[2]["width"] != 488. {
		t.Errorf("the arrow is %v wide, want 488", els[2]["width"])
	}
}
