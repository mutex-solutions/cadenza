package drawing

import (
	"strings"
	"testing"
)

func TestAShapesWordsAreCutBetweenCharacters(t *testing.T) {
	if got := firstOf("ab🇻🇳🇻🇳", 5); got != "ab🇻🇳…" {
		t.Errorf("its text: %+q", got)
	}
	if got := shapeName(object{"id": strings.Repeat("x", 39) + "🇻🇳"}, 0); got != `"`+strings.Repeat("x", 39)+`"` {
		t.Errorf("its id: %+q", got)
	}
	s := Scene{elements: []object{{"type": "text", "text": strings.Repeat("x", 19999) + "🇻🇳"}}}
	if got := s.Words(); got != strings.Repeat("x", 19999) {
		t.Errorf("what search has: …%+q", got[19990:])
	}
}
