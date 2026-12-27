package drawing

import (
	"strings"
	"testing"
)

func TestDrawingValueLimit(t *testing.T) {
	for _, doc := range []string{
		`{"type":"excalidraw","elements":[{"type":"line","points":[` + strings.Repeat("0,", 200000) + `0]}]}`,
		`{"type":"excalidraw","elements":[],"x":[` + strings.Repeat("0,", 900000) + `0]}`,
	} {
		if Check([]byte(doc), nil) == nil {
			t.Error("accepted too many JSON values")
		}
	}
	if Check([]byte(`{"type":"excalidraw","elements":[],"x":1e999}`), nil) == nil {
		t.Error("accepted an infinite extension number")
	}
}

func FuzzCheckSVG(f *testing.F) {
	f.Add([]byte(`<svg><path fill="url(#a)"/></svg>`))
	f.Add([]byte(`<svg><style>.a {fill: url(data:image/png;base64,AA==)}</style></svg>`))
	f.Fuzz(func(t *testing.T, b []byte) { _ = CheckSVG(b) })
}

func TestRemoveOnlyUnbindsRemovedEnds(t *testing.T) {
	b := []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"rectangle"},{"id":"b","type":"rectangle"},{"type":"arrow","id":"ar","startBinding":{"elementId":"a"},"endBinding":{"elementId":"b"}},{"type":"arrow","id":"other","startBinding":{"elementId":"external"}}]}`)
	out, err := Apply(b, nil, nil, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if els[2]["startBinding"] != nil || els[2]["endBinding"] == nil || els[3]["startBinding"] == nil {
		t.Errorf("wrong bindings after remove: %s", out)
	}
}

func TestDrawingLimitMessages(t *testing.T) {
	for _, tc := range []struct{ extra, want string }{
		{`"boundElements":[` + strings.Repeat(`{},`, 60_000) + `{}]`, "too many objects"},
		{strings.Repeat(`"a":0,`, 180_000) + `"a":0`, "too many fields"},
		{`"items":[` + strings.Repeat(`0,`, 200_000) + `0]`, "too many items"},
	} {
		doc := `{"type":"excalidraw","elements":[{"type":"line",` + tc.extra + `}]}`
		if err := Check([]byte(doc), nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

func valueCount(b []byte) int {
	var c sceneCost
	_ = c.scan(b)
	return c.values
}

func TestDrawingEditKeepsDenseShapeData(t *testing.T) {
	extra := `"extra":[` + strings.Repeat(`{"n":1},`, 100_000) + `{}]`
	scene := `{"type":"excalidraw","elements":[{"id":"a","type":"line","boundElements":[{"id":"b"}],` + extra + `}]}`
	out, err := Apply([]byte(scene), nil, []object{{"id": "a", "x": 5.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{extra, `"x":5`, `"boundElements":[{"id":"b"}]`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("edited drawing lost %.30s", want)
		}
	}
}
