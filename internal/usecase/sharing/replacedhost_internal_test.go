package sharing

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type stoppedClock struct{}

func (stoppedClock) Now() time.Time { return time.Unix(1, 0) }

// Which host took another's place is known while something of the account is
// under way, and forgotten after.
func TestReplacedHostsAreForgottenWhenNothingIsUnderWay(t *testing.T) {
	s := NewService(Deps{Clock: stoppedClock{}})
	s.noteReplaced("ana", "h_1", "h_2")
	_, send := s.action(t.Context(), "ana")
	change := s.followHosts("ana")
	s.noteReplaced("ana", "h_2", "h_3")
	change()
	if got := s.replacedBy("ana", "h_2"); got != "h_3" {
		t.Errorf("a send under way finds %q, want h_3", got)
	}
	if got := s.replacedBy(kernel.OwnerID("bao"), "h_2") + s.replacedBy("ana", "h_1"); got != "" {
		t.Errorf("found %q that nobody was sending to", got)
	}
	send()
	if len(s.moves) != 0 {
		t.Errorf("still kept: %v", s.moves)
	}
}
