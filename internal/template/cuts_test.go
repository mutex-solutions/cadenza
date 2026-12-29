package template

import (
	"strings"
	"testing"
)

func TestWordsAreCutBetweenCharacters(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	if got := pagedLabel(x(MaxShortChars-4), "🇻🇳"); got != x(MaxShortChars-4)+" / " {
		t.Errorf("a heading: …%+q", got[MaxShortChars-10:])
	}
	if got := shown(x(79) + "🇻🇳"); got != x(79)+"…" {
		t.Errorf("a warning: %+q", got)
	}
	if got := compact(x(54) + "🇻🇳"); got != `"`+x(54)+"..." {
		t.Errorf("a value: %+q", got)
	}
	if got := withinLimits([]Field{{Label: x(maxUseForChars-1) + "🇻🇳"}})[0].Label; got != x(maxUseForChars-1) {
		t.Errorf("a field: …%+q", got[maxUseForChars-10:])
	}
}
