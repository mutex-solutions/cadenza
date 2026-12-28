package drawing

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestAPictureIsNeverTheScene(t *testing.T) {
	for typ, want := range map[string]bool{
		media.TypeOctetStream: true, "application/vnd.excalidraw+json": true, // as stored, and as agents read it
		media.TypePNG: false, media.TypeWebP: false, media.TypeJPEG: false,
	} {
		if got := IsScene(media.FileRef{Name: "Plan.Excalidraw", Type: typ, Size: 9}); got != want {
			t.Errorf("%s named like a scene: %v, want %v", typ, got, want)
		}
	}
	if IsScene(media.FileRef{Name: "plan.png", Type: media.TypeOctetStream, Size: 9}) {
		t.Error("a file with another name is taken for the scene")
	}
}
