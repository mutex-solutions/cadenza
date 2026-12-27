package spec

import (
	"slices"
	"testing"
)

func TestDrawingContract(t *testing.T) {
	if !slices.Contains(ServerFeatures(), "drawings") {
		t.Error("missing drawings feature")
	}
	for _, name := range []string{"drawing-new", "drawing-save", "drawing-pictures", "draw"} {
		if !slices.ContainsFunc(Endpoints, func(e Endpoint) bool { return e.Name == name && e.Method == "POST" && e.Agent == (name == "draw") }) {
			t.Errorf("missing POST %s", name)
		}
	}
}
