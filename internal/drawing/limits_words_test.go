package drawing

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func drawingOf(n int, shape string) []byte {
	els := make([]string, n)
	for i := range els {
		els[i] = fmt.Sprintf(`{"id":"s%d",%s}`, i, shape)
	}
	return []byte(`{"type":"excalidraw","elements":[` + strings.Join(els, ",") + `]}`)
}

func TestARefusalSaysWhichLimitWithItsNumber(t *testing.T) {
	photos := map[string]any{}
	for i := range 21 {
		photos[fmt.Sprint(i)] = map[string]any{}
	}
	files, _ := json.Marshal(photos)
	for want, b := range map[string][]byte{
		"5,001 shapes, and a drawing can have up to 5,000": drawingOf(5001, `"type":"ellipse"`),
		"5,002 shapes, and a drawing can have up to 5,000": []byte(strings.TrimSuffix(string(drawingOf(5002, `"type":"ellipse"`)), "}") + `,"x":[` + strings.Repeat("0,", 180_000) + `0]}`),
		"21 pictures, and a drawing can have up to 20":     []byte(`{"type":"excalidraw","elements":[],"files":` + string(files) + `}`),
		"this drawing is 2.5 MB, over the 2 MB limit":      append(drawingOf(1, `"type":"ellipse"`), strings.Repeat(" ", MaxScene/4)+strings.Repeat(" ", MaxScene)...),
		"this drawing is just over the 2 MB limit":         append(drawingOf(1, `"type":"ellipse"`), strings.Repeat(" ", MaxScene)...),
	} {
		if err := Check(b, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if err := CheckSVG([]byte("<svg>" + strings.Repeat(" ", 4<<20) + "</svg>")); err == nil || !strings.Contains(err.Error(), "4 MB, over the 3 MB limit") {
		t.Errorf("a picture: %v", err)
	}
	add := make([]object, 4998)
	for i := range add {
		add[i] = object{"id": fmt.Sprintf("n%d", i), "type": "ellipse"}
	}
	if _, err := Apply([]byte(scene), add, nil, nil); err == nil || !strings.Contains(err.Error(), "5,001 shapes") {
		t.Errorf("draw: %v", err)
	}
}

// The web app writes a large drawing without what the editor fills in. What
// an agent writes has to fit in that form, or its human could never save it.
func TestAnAgentsDrawingFitsWhenItsHumanSavesIt(t *testing.T) {
	savable := func(b []byte) error {
		s, err := Read(b)
		if err != nil {
			t.Fatal(err)
		}
		return s.CheckSavable(len(b))
	}
	full := `"type":"rectangle","x":1,"y":2,"width":3,"height":4,"angle":0,"strokeColor":"#1e1e1e","backgroundColor":"transparent","fillStyle":"solid","strokeWidth":2,"strokeStyle":"solid","roughness":1,"opacity":100,"groupIds":[],"frameId":null,"roundness":null,"seed":1,"version":1,"versionNonce":1,"isDeleted":false,"boundElements":null,"updated":1,"link":null,"locked":false`
	for name, b := range map[string][]byte{
		"5,000 shapes with id and type":          drawingOf(5000, `"type":"ellipse"`),
		"5,000 shapes as the editor writes them": drawingOf(5000, full),
		"5,000 texts":                            drawingOf(5000, `"type":"text","text":"Quay","originalText":"Quay"`),
		"one long text, twice":                   drawingOf(1, `"type":"text","text":"`+strings.Repeat("x", MaxScene/2-100)+`","originalText":"`+strings.Repeat("x", MaxScene/2-100)+`"`),
	} {
		if err := savable(b); err != nil {
			t.Errorf("%s, %d bytes: %v", name, len(b), err)
		}
	}
	tight := drawingOf(5000, `"type":"ellipse","name":"`+strings.Repeat("x", 360)+`"`)
	if len(tight) > MaxScene {
		t.Fatal(len(tight))
	}
	if err := savable(tight); err == nil || !strings.Contains(err.Error(), "as the editor saves it") || !strings.Contains(err.Error(), "2 MB limit") {
		t.Errorf("%d bytes that grow past the limit in the editor: %v", len(tight), err)
	}
}
