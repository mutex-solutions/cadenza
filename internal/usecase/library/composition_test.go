package library

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

func TestComposedTitle(t *testing.T) {
	title := strings.Repeat("e\u0302\u0301", MaxTitle)
	a, err := NewOwnerArtifact("o", librarydomain.KindCanvas, title, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != strings.Repeat("ế", MaxTitle) {
		t.Error("stored title is not composed")
	}
	if _, err := NewOwnerArtifact("o", librarydomain.KindCanvas, title+"x", time.Time{}); err == nil {
		t.Error("accepted one more letter")
	}
}
