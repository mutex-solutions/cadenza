package cli

import (
	"strings"
	"testing"
)

// What replaced a question is a question or a post, and help names both.
func TestWaitHelpNamesBothReplacements(t *testing.T) {
	r := newFakeAPI(t).runText("wait", "--help")
	if out := r.out.String() + r.errOut.String(); !strings.Contains(out, "replaced_by q_…") || !strings.Contains(out, "p_…: a newer version without --review") {
		t.Errorf("help: %s", out)
	}
}
