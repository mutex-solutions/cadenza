package keytest_test

import (
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A helper answers again for the server, account and computer it is paired
// with, so a statement lost on the way needs no reset. For any other it
// refuses and stays where it is.
func TestPairedHelperAnswersAgainForTheSameServer(t *testing.T) {
	id := keytest.NewIdentity(1)
	at := keywire.Context{Server: "https://cadenza.example.com", Account: "o_1", Machine: "m_1"}
	first, err := id.Pair(at)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := id.Pair(at); err != nil || len(again.Body) == 0 || len(first.Body) == 0 {
		t.Errorf("the same server again: %v, want a statement", err)
	}
	for _, other := range []keywire.Context{
		{Server: "https://other.example.com", Account: "o_1", Machine: "m_1"},
		{Server: at.Server, Account: "o_2", Machine: "m_1"},
		{Server: at.Server, Account: "o_1", Machine: "m_2"},
	} {
		if _, err := id.Pair(other); !errors.Is(err, keyhelper.ErrPaired) {
			t.Errorf("%+v: %v, want ErrPaired", other, err)
		}
	}
	if id.Context() != at {
		t.Errorf("belongs to %+v", id.Context())
	}
}

// What ended stays ended: no later leave brings a finished permit back.
func TestFinishedPermitGivesNoLeaveAgain(t *testing.T) {
	p := keytest.NewPermit(nil)
	p.Allow()
	p.Finish(keyhelper.Ending{Reason: "stop", Closed: true})
	p.Allow()
	if p.Allowed() == nil {
		t.Error("allowed again after it ended")
	}
	if _, err := p.Lease(); err == nil {
		t.Error("a new lease after it ended")
	}
	select {
	case e := <-p.Ended():
		if e.Reason != "stop" {
			t.Errorf("ended with %+v", e)
		}
	default:
		t.Error("nobody is told why")
	}
}
