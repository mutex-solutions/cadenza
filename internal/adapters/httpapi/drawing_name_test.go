package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// The picture of a drawing doesn't take the scene's name: who opens the
// drawing finds the scene by it.
func TestADrawingsPictureIsNotNamedLikeItsScene(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	x := w.editor(t, id)
	in := specmap.DrawingFromSpec(w.reviewScene(t, w.maiToken, "second"))
	in.BaseVersion = 1
	in.PNG = w.reviewPut(t, w.maiToken, "Map.Excalidraw", media.TypePNG, "pixels")
	if _, err := w.Library.SaveDrawing(t.Context(), x, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a picture named like the scene: %v", err)
	}
}
