package mention

import (
	"strings"
	"testing"
)

// Reading the longest text for names takes less than one piece of memory per
// line, not a table built again for every line.
func TestFindOnTheLongestTextStaysSmall(t *testing.T) {
	const lines = 25_000
	text := strings.Repeat("@ab\n", lines)
	var found int
	perLine := testing.AllocsPerRun(2, func() { found = len(Find(text)) }) / lines
	if found != lines {
		t.Fatalf("found %d names, want %d", found, lines)
	}
	if perLine >= 1 {
		t.Errorf("%.1f pieces of memory for each line, want less than one", perLine)
	}
}
