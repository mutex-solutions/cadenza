// Local tools also handle errors raised while preparing the answer.

package mcptools

import (
	"strings"
	"testing"
)

type brokenAnswer struct{}

func (brokenAnswer) MarshalJSON() ([]byte, error) { panic("private answer") }

func TestLocalToolPanicReturnsAnErrorAndKeepsTheSession(t *testing.T) {
	cs, b := connect(t, false)
	b.out = brokenAnswer{}
	got := call(t, cs, "files", map[string]string{"reply_id": "r_1"})
	if !got.IsError || !strings.Contains(text(got), "the tool failed") || strings.Contains(text(got), "private answer") {
		t.Fatalf("want a plain tool error, got %+v", got)
	}
	if next := call(t, cs, "list", Empty{}); next.IsError {
		t.Fatal(text(next))
	}
}
