package sharingdomain

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestRecipientAnswersAndUndo(t *testing.T) {
	r := NewRecipient("c", "bao", AsRequest, false, now)
	if !r.Visible() || r.State != ShareRequest {
		t.Fatalf("new request: %+v", r)
	}
	if err := r.Decide("maybe", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown answer: %v", err)
	}
	if err := r.Decide(ShareDecline, now); err != nil || r.Visible() {
		t.Fatalf("declined: %+v %v", r, err)
	}
	if err := r.Decide(ShareAcceptOnce, now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered twice: %v", err)
	}
	if err := r.Undo(now); err != nil || r.State != ShareRequest {
		t.Fatalf("undo: %+v %v", r, err)
	}
	if err := r.Undo(now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("nothing to undo: %v", err)
	}
}

// Dropped copies are never shown; a hidden one comes back on undo.
func TestRecipientDroppedAndHidden(t *testing.T) {
	blocked := NewRecipient("c", "bao", Drop, true, now)
	dropped := NewRecipient("c", "bao", Drop, false, now)
	if blocked.Visible() || dropped.Visible() || blocked.State != ShareBlocked {
		t.Fatalf("dropped copies are never shown: %+v %+v", blocked, dropped)
	}
	accepted := NewRecipient("c", "bao", Accept, false, now)
	accepted.Hide(now)
	if accepted.Visible() || accepted.Undo(now) != nil || accepted.State != ShareAccepted {
		t.Fatalf("a hidden copy comes back on undo: %+v", accepted)
	}
}

func TestRecipientAcceptAndUnhide(t *testing.T) {
	r := NewRecipient("c", "bao", AsRequest, false, now)
	r.AcceptRequest(now)
	if r.State != ShareAccepted || r.Prev != ShareRequest {
		t.Fatalf("accept: %+v", r)
	}
	r.Hide(now)
	r.Unhide(now)
	if r.State != ShareAccepted {
		t.Fatalf("unhide: %+v", r)
	}
	r.Open(now)
	r.Open(now.Add(time.Hour))
	if !r.OpenedAt.Equal(now) {
		t.Fatal("the first opening counts")
	}
}

// Of two copies of one original the person sees one, which stands as the
// other did; the hidden one can't be brought back by Undo.
func TestRecipientTakePlace(t *testing.T) {
	older, latest := NewRecipient("c1", "bao", AsRequest, false, now), NewRecipient("c2", "bao", AsRequest, false, now)
	older.AcceptRequest(now)
	latest.TakePlace(older, now)
	if latest.State != ShareAccepted || latest.Prev != ShareRequest || older.Visible() || older.Undo(now) == nil {
		t.Fatalf("latest %+v older %+v", latest, older)
	}
	waiting, always := NewRecipient("c3", "bao", AsRequest, false, now), NewRecipient("c4", "bao", Accept, false, now)
	always.TakePlace(waiting, now)
	if always.State != ShareAccepted {
		t.Fatalf("a copy already accepted became a request: %+v", always)
	}
}
