package mcptools

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// A reply's answer lists the names in it, and says when they are more than
// one text looks up.
func TestAReplySaysWhenNotEveryNameWasLookedUp(t *testing.T) {
	for n, want := range map[int]bool{0: false, 1: false, mention.MaxNames: false, mention.MaxNames + 1: true} {
		var text strings.Builder
		for i := range n {
			fmt.Fprintf(&text, "@name%d ", i)
		}
		out := ReplyAnswer(text.String())
		if _, said := out["warnings"]; said != want || out["ok"] != true {
			t.Errorf("%d names: %v", n, out["warnings"])
		}
	}
}
