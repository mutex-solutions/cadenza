package media

import (
	"strings"
	"testing"
)

func TestDrawingFile(t *testing.T) {
	f := FileRef{Name: "a.excalidraw", SHA256: strings.Repeat("a", 64), Type: TypeOctetStream, Size: 1}
	if f.Shown().Type != "application/vnd.excalidraw+json" || f.Shown().Stored() != f {
		t.Error("missing drawing type")
	}
	f.Drawing = &DrawingPictures{SVG: "bad"}
	if f.Validate() == nil {
		t.Error("accepted unverified drawing metadata")
	}
}
