package kernel

import (
	"strings"
	"testing"
)

// Names of any length are answered at once: a file from elsewhere may hold
// ones of a megabyte.
func TestNearestLeavesLongNamesAlone(t *testing.T) {
	// Each letter compared makes a row, so no row is no comparison.
	some := strings.Repeat("a", 4<<10)
	for _, c := range [][2]string{{some, some + "b"}, {some, "arrow"}, {"arow", some}} {
		words := []string{c[1]}
		if rows := testing.AllocsPerRun(1, func() { Nearest(c[0], words) }); rows != 0 {
			t.Fatalf("compared a name of %d letters with one of %d in %.0f rows", len(c[0]), len(c[1]), rows)
		}
	}
	long := strings.Repeat("a", 1<<20)
	for _, c := range [][2]string{{long, long + "b"}, {long, "arrow"}, {"arow", long}} {
		if near := Nearest(c[0], []string{c[1]}); near != "" {
			t.Errorf("found %d letters for a name of %d", len(near), len(c[0]))
		}
	}
	if near := Nearest("arow", []string{long, "arrow"}); near != "arrow" {
		t.Errorf("beside a long name it found %q", near)
	}
}
