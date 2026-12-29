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

func TestBareAddressChecksEachWordOnce(t *testing.T) {
	for _, word := range []string{"www.example.org/www.example.org", "https://example.org/https://example.org"} {
		s := inline{text: word + " @mai", work: len(word)}
		s.i = strings.IndexAny(word, "w:")
		want := s.i
		for s.i < len(word) {
			s.step()
		}
		if s.work != want {
			t.Errorf("%q: work left %d, want %d after one look ahead", word, s.work, want)
		}
	}
}

// Twice as many lines that could stand under a table's head, but are too far
// in for it, take twice the steps and not four times.
func TestLinesFarInAreLookedAtOnce(t *testing.T) {
	steps := func(lines int) int {
		blocks, _ := splitBlocks("@mai" + strings.Repeat("\n\t-|-", lines))
		if len(blocks) != 1 || len(blocks[0].farIn.numbers) != lines {
			t.Fatalf("%d lines are read as %d blocks", lines, len(blocks))
		}
		return blocks[0].farIn.steps
	}
	few, many := steps(1_000), steps(2_000)
	if few < 1_000 || many > 2*few+2 {
		t.Errorf("%d steps for 1,000 lines and %d for 2,000", few, many)
	}
}
