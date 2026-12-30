package access_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// A pairing nobody approved is forgotten an hour after its code expired; the
// computer that started it heard "expired" long before. One that waits, and
// one that was approved but not picked up, stay; the latter for a day, and then
// its computer goes from the list with it.
func TestOldPairingsAreCleanedUp(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	pair := func() access.PairStartOutput {
		t.Helper()
		start, err := e.Access.PairStart(ctx, "laptop", access.PairOrigin{})
		must(t, err)
		return start
	}
	left, approved, used, never := pair(), pair(), pair(), pair()
	for _, s := range []access.PairStartOutput{approved, used, never} {
		_, err := e.Access.PairApprove(ctx, owner, s.Code, "")
		must(t, err)
	}
	_, err := e.Access.PairPoll(ctx, used.PairID, used.Secret)
	must(t, err)

	e.Clock.Advance(11 * time.Minute)
	_, err = e.Signin.CleanSteps(ctx)
	must(t, err)
	if poll, err := e.Access.PairPoll(ctx, left.PairID, left.Secret); err != nil || poll.Status != access.PairExpired {
		t.Fatalf("just expired: %+v, %v", poll, err)
	}

	e.Clock.Advance(time.Hour)
	waiting := pair()
	_, err = e.Signin.CleanSteps(ctx)
	must(t, err)
	for name, s := range map[string]access.PairStartOutput{"unanswered": left, "used": used} {
		if _, err := e.Store.Access().GetPairing(ctx, s.PairID); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v, want it gone", name, err)
		}
	}
	if poll, err := e.Access.PairPoll(ctx, waiting.PairID, waiting.Secret); err != nil || poll.Status != access.PairPending {
		t.Errorf("waiting: %+v, %v", poll, err)
	}
	if poll, err := e.Access.PairPoll(ctx, approved.PairID, approved.Secret); err != nil || poll.MachineKey == "" {
		t.Errorf("approved: %+v, %v", poll, err)
	}

	e.Clock.Advance(24 * time.Hour)
	_, err = e.Signin.CleanSteps(ctx)
	must(t, err)
	if _, err := e.Access.PairPoll(ctx, never.PairID, never.Secret); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("never picked up: %v, want it gone", err)
	}
	machines, err := e.Store.Access().ListMachines(ctx, owner)
	must(t, err)
	if len(machines) != 2 {
		t.Errorf("%d computers, want the two that fetched their key", len(machines))
	}
}
