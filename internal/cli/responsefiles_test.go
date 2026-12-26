package cli

import (
	"strings"
	"testing"
)

// Windows drops dots and spaces at the end of a file name, and what follows a
// colon names a part of the same file.
func TestAFileNamedLikeInstructionsIsSavedUnderAnotherName(t *testing.T) {
	for name, renamed := range map[string]bool{
		"CLAUDE.md": true, "CLAUDE.md.": true, "CLAUDE.md ": true, "AGENTS.md. .": true, "claude.md::$DATA": true,
		"claude.md :x": true, ".mcp.json.": true,
		"notes.md": false, "notes.md.": false, "my CLAUDE.md": false, "a: CLAUDE.md": false, "...": false,
	} {
		want := name
		if renamed {
			want = "sent-" + name
		}
		if got := uniqueName(name, map[string]bool{}); got != want {
			t.Errorf("%q is saved as %q, want %q", name, got, want)
		}
	}
	used := map[string]bool{}
	if uniqueName("CLAUDE.md.", used); !strings.HasPrefix(uniqueName("CLAUDE.md.", used), "sent-") {
		t.Error("a second one is saved as an agent's instructions")
	}
}
