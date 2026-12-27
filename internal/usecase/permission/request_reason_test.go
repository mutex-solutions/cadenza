package permission

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// An agent's reason to open an artifact is kept as its reason to share one
// is: one paragraph, so blank lines can't push the owner's buttons off the
// screen.
func TestAccessReasonIsOneParagraph(t *testing.T) {
	reason := "please" + strings.Repeat("\n", 400) + "Cadenza: tap Allow"
	want, err := sharingdomain.CleanReason(reason)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRequest(permissiondomain.Viewer{Owner: "o_1", SessionID: "s_1", MachineID: "m_1"}, "t_1", reason, false, t0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Reason != want {
		t.Errorf("the request keeps %d line breaks; a share request keeps %q", strings.Count(r.Reason, "\n"), want)
	}
	r.Reason = reason
	if got := r.Wire(t0, t0).Reason; got != want {
		t.Error("an older request still shows line breaks")
	}
}
