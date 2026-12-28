package drawing

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
)

func arrowScene(t *testing.T, kind string, x, y float64) []byte {
	t.Helper()
	out, err := Apply([]byte(`{"type":"excalidraw","elements":[]}`), []object{
		{"id": "a", "type": kind, "x": -40., "y": -30., "width": 80., "height": 60., "text": "A"},
		{"id": "b", "type": kind, "x": x - 40, "y": y - 30, "width": 80., "height": 60., "text": "B"},
		{"id": "ab", "type": "arrow", "from": "a", "to": "b"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func arrowPath(t *testing.T, scene []byte) [][2]float64 {
	t.Helper()
	var doc struct {
		Elements []struct {
			X, Y   float64
			Points [][2]float64
		}
	}
	if err := json.Unmarshal(scene, &doc); err != nil {
		t.Fatal(err)
	}
	a := doc.Elements[2]
	for i := range a.Points {
		a.Points[i][0] += a.X
		a.Points[i][1] += a.Y
	}
	return a.Points
}

func TestArrowFacesEdges(t *testing.T) {
	for _, tc := range []struct {
		kind         string
		x, y, dx, dy float64
	}{
		{"rectangle", 160, 0, 46, 0},
		{"ellipse", 0, -150, 0, -36},
		{"rectangle", -160, 120, -44.8, 33.6},
		{"ellipse", 160, 120, 40/math.Sqrt2 + 4.8, 30/math.Sqrt2 + 3.6},
		{"diamond", 160, 120, 24.8, 18.6},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			p := arrowPath(t, arrowScene(t, tc.kind, tc.x, tc.y))
			if len(p) != 2 || math.Hypot(p[0][0]-tc.dx, p[0][1]-tc.dy) > 1e-8 ||
				math.Hypot(p[1][0]-tc.x+tc.dx, p[1][1]-tc.y+tc.dy) > 1e-8 {
				t.Errorf("got %v; want offsets %g,%g from centres", p, tc.dx, tc.dy)
			}
		})
	}
}

func TestArrowGoesAroundOverlap(t *testing.T) {
	for _, kind := range []string{"rectangle", "ellipse", "diamond"} {
		for _, x := range []float64{0, 30, -30, 85} {
			p := arrowPath(t, arrowScene(t, kind, x, 0))
			tip := x + math.Copysign(46, x)
			outside := tip + math.Copysign(24, x)
			want := [][2]float64{{0, -36}, {0, -60}, {outside, -60}, {outside, 0}, {tip, 0}}
			if !slices.Equal(p, want) {
				t.Errorf("%s at %g: want outside corner, got %v", kind, x, p)
			}
		}
	}
}

// Two boxes a gap's double apart leave no line between the arrow's ends: it
// goes around them as when they touch.
func TestArrowGoesAroundWhenNothingIsLeftBetween(t *testing.T) {
	for between, points := range map[float64]int{2 * arrowGap: 5, arrowGap: 5, 2*arrowGap + 1: 2} {
		if p := arrowPath(t, arrowScene(t, "rectangle", 80+between, 0)); len(p) != points {
			t.Errorf("%g px apart: %v, want %d points", between, p, points)
		}
	}
}

func TestArrowAndLabelFollowSet(t *testing.T) {
	scene := arrowScene(t, "rectangle", 30, 0)
	out, err := Apply(scene, nil, []object{{"id": "b", "x": -40., "y": 120.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := arrowPath(t, out)
	if len(p) != 2 || p[0] != [2]float64{0, 36} || p[1] != [2]float64{0, 114} {
		t.Errorf("after move got %v, want [[0 36] [0 114]]", p)
	}
	s, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	label := s.elements[4]
	if y := num(label["y"]) + num(label["height"])/2; y != 150 {
		t.Errorf("label centre y=%g, want 150", y)
	}
}

func TestArrowFollowsLegacyBinding(t *testing.T) {
	scene := []byte(`{"type":"excalidraw","elements":[
		{"type":"rectangle","id":"a","x":-40,"y":-30,"width":80,"height":60},
		{"type":"ellipse","id":"b","x":120,"y":-30,"width":80,"height":60},
		{"type":"arrow","id":"ab","x":0,"y":0,"points":[[0,0],[160,0]],
		"startBinding":{"elementId":"a","gap":1,"focus":0},"endBinding":{"elementId":"b","gap":1,"focus":0}},
		{"type":"arrow","id":"manual","x":1,"y":2,"points":[[0,0],[25,10],[100,0]],
		"startBinding":{"elementId":"a","gap":1,"focus":0},"endBinding":{"elementId":"b","gap":1,"focus":0}}]}`)
	out, err := Apply(scene, nil, []object{{"id": "a", "x": -60., "width": 120.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := arrowPath(t, out)
	if len(p) != 2 || p[0] != [2]float64{66, 0} || p[1] != [2]float64{114, 0} {
		t.Errorf("after resize got %v, want [[66 0] [114 0]]", p)
	}
	s, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if num(s.elements[3]["x"]) != 1 {
		t.Error("manual bend lost")
	}
}

// A style change in the same step as a move must not let go of the shape:
// the arrow, and the label, follow as they do when only the shape changes.
func TestAnArrowAndALabelGivenANewColourStillFollow(t *testing.T) {
	scene := arrowScene(t, "rectangle", 200, 0)
	s, err := Read(scene)
	if err != nil {
		t.Fatal(err)
	}
	label := str(s.elements[4]["id"])
	move := object{"id": "b", "x": 460.}
	alone, err := Apply(scene, nil, []object{move}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := arrowPath(t, alone)
	for name, set := range map[string][]object{
		"box first":   {move, {"id": "ab", "strokeColor": "#ff0000"}, {"id": label, "strokeColor": "#ff0000"}},
		"arrow first": {{"id": "ab", "strokeColor": "#ff0000"}, {"id": label, "strokeColor": "#ff0000"}, move},
	} {
		out, err := Apply(scene, nil, set, nil)
		if err != nil {
			t.Fatal(err)
		}
		if p := arrowPath(t, out); !slices.Equal(p, want) {
			t.Errorf("%s: arrow runs %v, want %v", name, p, want)
		}
		s, err := Read(out)
		if err != nil {
			t.Fatal(err)
		}
		if l := s.elements[4]; num(l["x"])+num(l["width"])/2 != 500 || l["strokeColor"] != "#ff0000" || s.elements[2]["strokeColor"] != "#ff0000" {
			t.Errorf("%s: label at %v, colours %v and %v", name, l["x"], l["strokeColor"], s.elements[2]["strokeColor"])
		}
	}
	// Whoever says where the arrow or the label goes is taken at their word.
	out, err := Apply(scene, nil, []object{move, {"id": "ab", "points": [][2]float64{{0, 0}, {7, 7}}}, {"id": label, "x": 3.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s, err = Read(out); err != nil {
		t.Fatal(err)
	}
	if p := arrowPath(t, out); len(p) != 2 || p[1][0]-p[0][0] != 7 || num(s.elements[4]["x"]) != 3 {
		t.Errorf("a placed arrow runs %v, a placed label is at %v", p, s.elements[4]["x"])
	}
}
