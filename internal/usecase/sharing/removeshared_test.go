package sharing_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A removed copy is gone for its recipient until Undo. The sender sees no
// difference and stays someone the recipient always accepts.
func TestRemoveSharedAndUndo(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.chi, string(f.ana), true))
	f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	_, err := f.Sharing.SharedCopy(ctx, f.chi, id)
	must(t, err)
	before, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)

	wantKind(t, f.Sharing.RemoveShared(ctx, f.bao, id), kernel.KindNotFound, "someone else's copy")
	must(t, f.Sharing.RemoveShared(ctx, f.chi, id))
	assertShareHidden(t, f, f.chi, id)
	must(t, f.Sharing.RemoveShared(ctx, f.chi, id)) // again after a lost answer
	after, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if len(after.Copies) != 1 || after.Copies[0].State != before.Copies[0].State || after.Copies[0].State != sharingdomain.CopyOpened {
		t.Fatalf("the sender sees %+v, before it was %+v", after.Copies, before.Copies)
	}

	it, err := f.Sharing.Undo(ctx, f.chi, id)
	must(t, err)
	if got := f.shared(t, f.chi); it.State != sharingdomain.ShareAccepted || len(got) != 1 || got[0].Title != "Plan" {
		t.Fatalf("after Undo: %+v, list %+v", it, got)
	}
	page, err := f.Sharing.Person(ctx, f.chi, string(f.ana))
	must(t, err)
	if !page.Always {
		t.Fatal("removing a copy and Undo stopped Always accept")
	}
}

func TestRemoveSharedNeedsAnAcceptedCopy(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	wantKind(t, f.Sharing.RemoveShared(ctx, f.chi, id), kernel.KindConflict, "a request")
	_, err := f.Sharing.Decide(ctx, f.chi, id, sharingdomain.ShareDecline)
	must(t, err)
	wantKind(t, f.Sharing.RemoveShared(ctx, f.chi, id), kernel.KindNotFound, "a declined one")
}

// Someone sent one original to a handle and to an email: both leave, so the
// second doesn't show in the place of the first, and both come back.
func TestRemoveSharedTakesEveryCopyOfTheOriginal(t *testing.T) {
	h := newHostSide(t)
	must(t, h.Sharing.Always(ctx, h.bao, string(h.ana), true))
	first := h.receive(t, "@bao", 1).ID
	shown := h.receive(t, h.email(t, h.bao), 2).ID
	h.only(t, shown, sharingdomain.ShareAccepted, "both sent")

	must(t, h.Sharing.RemoveShared(ctx, h.bao, shown))
	h.none(t, "after removing it")
	_, err := h.Sharing.Undo(ctx, h.bao, shown)
	must(t, err)
	h.only(t, shown, sharingdomain.ShareAccepted, "after Undo")
	_, err = h.Sharing.SharedCopy(ctx, h.bao, first)
	must(t, err)
}

// Undo brings back what that removal took, not what was removed before it.
func TestUndoLeavesAnEarlierRemovalAlone(t *testing.T) {
	h := newHostSide(t)
	must(t, h.Sharing.Always(ctx, h.bao, string(h.ana), true))
	first := h.receive(t, "@bao", 1).ID
	must(t, h.Sharing.RemoveShared(ctx, h.bao, first))
	h.Clock.Advance(time.Minute)
	second := h.receive(t, h.email(t, h.bao), 2).ID
	must(t, h.Sharing.RemoveShared(ctx, h.bao, second))
	_, err := h.Sharing.Undo(ctx, h.bao, second)
	must(t, err)
	h.only(t, second, sharingdomain.ShareAccepted, "after Undo")
	_, err = h.Sharing.SharedCopy(ctx, h.bao, first)
	wantKind(t, err, kernel.KindNotFound, "the one removed before")
}

// The answer to Undo got lost and the person presses it again: the copy is
// back, so that is no error, as for a second Remove.
func TestUndoARemovalAgainAfterALostAnswer(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.chi, string(f.ana), true))
	f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	must(t, f.Sharing.RemoveShared(ctx, f.chi, id))
	for range 2 {
		it, err := f.Sharing.Undo(ctx, f.chi, id)
		must(t, err)
		if it.State != sharingdomain.ShareAccepted {
			t.Fatalf("after Undo: %+v", it)
		}
	}
}

// An update of a removed copy doesn't bring it back; one sent anew arrives.
func TestRemovedCopyStaysAwayUntilSentAnew(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1).ID
	h.decide(t, first, sharingdomain.ShareAcceptOnce)
	must(t, h.Sharing.RemoveShared(ctx, h.bao, first))
	h.Clock.Advance(time.Minute)
	_, err := h.Sharing.ReceiveUpdate(ctx, h.key, first, h.copyOf("@bao", 2))
	must(t, err)
	h.none(t, "after an update")

	second := h.receive(t, "@bao", 3).ID
	h.only(t, second, sharingdomain.ShareRequest, "sent anew")
}

// A block since the removal holds: Undo must not show the sender's work.
func TestUndoBringsNothingBackFromSomeoneBlocked(t *testing.T) {
	for _, away := range []string{sharingdomain.ShareRemoved, sharingdomain.ShareDeclined} {
		t.Run(away, func(t *testing.T) {
			f := setup(t)
			f.send(t, "@chi")
			id := f.shared(t, f.chi)[0].ID
			answer := sharingdomain.ShareAcceptOnce
			if away == sharingdomain.ShareDeclined {
				answer = sharingdomain.ShareDecline
			}
			_, err := f.Sharing.Decide(ctx, f.chi, id, answer)
			must(t, err)
			if away == sharingdomain.ShareRemoved {
				must(t, f.Sharing.RemoveShared(ctx, f.chi, id))
			}
			must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), true))
			_, err = f.Sharing.Undo(ctx, f.chi, id)
			wantKind(t, err, kernel.KindConflict, "Undo after a block")
			assertShareHidden(t, f, f.chi, id)
			must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), false))
			_, err = f.Sharing.Undo(ctx, f.chi, id)
			must(t, err)
		})
	}
}
