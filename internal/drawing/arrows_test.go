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
