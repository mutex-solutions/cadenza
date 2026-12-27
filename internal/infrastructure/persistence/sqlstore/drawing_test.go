package sqlstore

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestDrawingHashes(t *testing.T) {
	got := fileHashes([]media.FileRef{{SHA256: "scene", Drawing: &media.DrawingPictures{SVG: "light", SVGDark: "dark", PNG: "png", Inside: []media.DrawingImage{{SHA256: "photo", PreviewSHA256: "thumb"}}}}})
	for _, h := range []string{"scene", "light", "dark", "png", "photo", "thumb"} {
		if !slices.Contains(got, h) {
			t.Errorf("not indexed: %s", h)
		}
	}
}

func TestBlockHashes(t *testing.T) {
	got := fileHashes([]media.FileRef{{SHA256: "page", Block: &media.BlockUse{Pictures: []media.DrawingImage{{SHA256: "photo", PreviewSHA256: "thumb"}}}}})
	for _, h := range []string{"page", "photo", "thumb"} {
		if !slices.Contains(got, h) {
			t.Errorf("not indexed: %s", h)
		}
	}
}
