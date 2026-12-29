package drawing

import (
	"strings"
	"testing"
)

func TestADescriptionCountsAndMeasuresTheShapes(t *testing.T) {
	const box = `"type":"rectangle","x":40,"y":20,"width":80,"height":60`
	for want, n := range map[string]int{
		"drawing · version 3 · 1 shape · 80×60\n":  1,
		"drawing · version 3 · 2 shapes · 80×60\n": 2,
	} {
		s, err := Read(drawingOf(n, box))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Describe(3, nil); !strings.HasPrefix(got, want) {
			t.Errorf("got %q, want it to start with %q", got, want)
		}
	}
}

func TestAChangedDrawingMayHaveTheMostShapes(t *testing.T) {
	out, err := Apply(drawingOf(MaxShapes-1, `"type":"ellipse"`), []object{{"id": "last", "type": "ellipse"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := Read(out); err != nil || s.Count() != MaxShapes {
		t.Errorf("%d shapes, %v", s.Count(), err)
	}
}

func TestAChangedDrawingMayFillTheLimit(t *testing.T) {
	change := func(name string) ([]byte, error) {
		return Apply(drawingOf(1, `"type":"ellipse","name":"`+name+`"`), nil, []object{{"id": "s0", "x": 9.}}, nil)
	}
	small, err := change("")
	if err != nil {
		t.Fatal(err)
	}
	room := MaxScene - len(small)
	if out, err := change(strings.Repeat("x", room)); err != nil || len(out) != MaxScene {
		t.Errorf("%d bytes of %d: %v", len(out), MaxScene, err)
	}
	if _, err := change(strings.Repeat("x", room+1)); err == nil {
		t.Error("accepted one byte more")
	}
}
