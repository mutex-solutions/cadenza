package mention

import (
	"strings"
	"testing"
)

// Past MaxMarks the page shows _@ma_ with its marks, which are then no longer
// italics around @ma.
func TestATextDrawnWithoutMarksNamesNobody(t *testing.T) {
	for runs, want := range map[int]int{MaxMarks: 1, MaxMarks + 1: 0} {
		text := strings.Repeat("*_", runs/2) + strings.Repeat("*", runs%2) + "\n\n_@ma_"
		if got := Find(text); len(got) != want {
			t.Errorf("%d marks: found %v, want %d", runs, got, want)
		}
	}
}
