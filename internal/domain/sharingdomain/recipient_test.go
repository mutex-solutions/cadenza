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

// The latest answer counts, a decline when two came at once. A request, a
// block and a copy dropped on arrival are no answer.
func TestLastDecision(t *testing.T) {
	answered := func(state, prev string, at time.Time) Recipient {
		return Recipient{State: state, Prev: prev, UpdatedAt: at}
	}
	later := now.Add(time.Minute)
	none := []Recipient{answered(ShareRequest, "", now), answered(ShareBlocked, ShareRequest, now), answered(ShareDeclined, "", now)}
	for want, rs := range map[string][]Recipient{
		"":              none,
		ShareAcceptOnce: append(none, answered(ShareDeclined, ShareRequest, now), answered(ShareAccepted, "", later)),
		ShareDecline:    append(none, answered(ShareAccepted, ShareRequest, now), answered(ShareDeclined, ShareRequest, now)),
	} {
		if got := LastDecision(rs); got != want {
			t.Errorf("%+v: %q, want %q", rs, got, want)
		}
	}
}
