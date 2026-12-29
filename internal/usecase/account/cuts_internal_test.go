package account

import (
	"strings"
	"testing"
)

func TestANameLeftOutIsCutBetweenCharacters(t *testing.T) {
	x := strings.Repeat("x", 39)
	got := leftOutNames(map[catalogVersion]bool{{LeftOut{"block", x + "🇻🇳"}, 1}: true})
	if len(got) != 1 || got[0].Name != x {
		t.Fatalf("shown as %+q", got)
	}
}
