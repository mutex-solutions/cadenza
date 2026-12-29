package drawing

import (
	"strings"
	"testing"
)

// The web app opens a shape with what it needs filled in and writes that on
// every save, so it counts before an agent's drawing is stored.
func TestWhatTheEditorAddsToAShapeCounts(t *testing.T) {
	for name, c := range map[string]struct {
		shape string
		adds  int // bytes the web app's mend and lean write that the file has not
	}{
		"a text with size 0":         {`"type":"text","x":1,"y":1,"width":1,"height":1,"fontSize":0`, len(`"fontSize":20,"lineHeight":1.25,"fontFamily":6,`) - len(`"fontSize":0,`)},
		"a text with only a size":    {`"type":"text","x":1,"y":1,"width":1,"height":1,"fontSize":20`, len(`"lineHeight":1.25,"fontFamily":6,`)},
		"a text with no line height": {`"type":"text","x":1,"y":1,"width":1,"height":1,"fontSize":20,"fontFamily":6,"lineHeight":0`, len(`"lineHeight":1.25,`) - len(`"lineHeight":0,`)},
		"an arrow without heads":     {`"type":"arrow","x":1,"y":1,"width":1,"height":1,"points":[[0,0],[1,1]]`, len(`"endArrowhead":"arrow",`)},
	} {
		t.Run(name, func(t *testing.T) {
			b := drawingOf(4999, c.shape)
			// One long name brings the file as near to the limit as what the app adds.
			fill := MaxScene - len(b) - 4999*c.adds + 1000
			b = []byte(strings.TrimSuffix(string(b), "]}") + `,{"id":"long","type":"rectangle","x":1,"y":1,"width":1,"height":1,"name":"` + strings.Repeat("x", fill) + `"}]}`)
			if len(b) > MaxScene {
				t.Fatal(len(b))
			}
			s, err := Read(b)
			if err != nil {
				t.Fatal(err)
			}
			if s.CheckSavable(len(b)) == nil {
				t.Errorf("accepted %d bytes; the web app would write %d and refuse them", len(b), len(b)+4999*c.adds)
			}
		})
	}
}
