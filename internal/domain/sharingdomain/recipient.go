package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Recipient is one person a copy was sent to, and where it stands for
// them.
type Recipient struct {
	CopyID string
	Person kernel.OwnerID
	State  string
	// Prev is the state before the last answer, so it can be undone.
	Prev string
	// OpenedAt is when the person first opened it while they always accept
	// from the sender, who is told; zero until then.
	OpenedAt time.Time
	// Delivered is whether the sender sees the copy as sent: the person always
	// accepted from them when it arrived, or has since. It never goes back, so
	// no later answer shows.
	Delivered bool
	CreatedAt time.Time
	UpdatedAt time.Time
	// Page is a public page the person was told about. Its sender is never
	// told that it was opened, so OpenedAt and Delivered mean nothing.
	Page bool
	// ToldAt is when its owner first told them about the page by handle, zero
	// when only an email address of theirs was used. It counts as one send.
	ToldAt time.Time
}

// NewRecipient is a copy reaching person as d decided.
func NewRecipient(copyID string, person kernel.OwnerID, d Delivery, blocked bool, now time.Time) *Recipient {
	state := ShareRequest
	switch {
	case d == Accept:
		state = ShareAccepted
	case d == Drop && blocked:
		state = ShareBlocked
	case d == Drop:
		state = ShareDeclined
	}
	return &Recipient{CopyID: copyID, Person: person, State: state, CreatedAt: now, UpdatedAt: now}
}

// Visible reports whether the person sees the copy at all.
func (r *Recipient) Visible() bool {
	return r.State == ShareRequest || r.State == ShareAccepted
}

// TellAgain reports whether telling the person about the page once more
// starts over. It does nothing while they have it or turned it down
// themselves; one they took out, or that never reached them, asks again.
func (r *Recipient) TellAgain() bool {
	return !r.Visible() && (r.State != ShareDeclined || r.Prev == "")
}

// Decide answers a share request. Blocking also blocks the sender,
// which the service records.
func (r *Recipient) Decide(decision string, now time.Time) error {
	if r.State != ShareRequest {
		return kernel.Conflict("this share was already answered").WithFix("use Undo to change your answer")
	}
	var next string
	switch decision {
	case ShareAcceptOnce, ShareAcceptAlways:
		next = ShareAccepted
	case ShareDecline:
		next = ShareDeclined
	case ShareBlock:
		next = ShareBlocked
	default:
		return kernel.Invalid("unknown answer %q", decision).
			WithFix("use %q, %q, %q or %q", ShareAcceptOnce, ShareAcceptAlways, ShareDecline, ShareBlock)
	}
	r.Prev, r.State, r.UpdatedAt = r.State, next, now
	return nil
}

// Remove takes an accepted copy out of the person's library; Undo brings it
// back. Again on a removed one changes nothing, as after a lost answer.
func (r *Recipient) Remove(now time.Time) error {
	switch r.State {
	case ShareRemoved:
	case ShareAccepted:
		r.Leave(now)
	default:
		return kernel.Conflict("this isn't in your library yet: it waits for your answer").WithFix("choose Decline to turn it down")
	}
	return nil
}

// Leave is Remove reaching another copy of the same original, whether the
// person accepted that one or not.
func (r *Recipient) Leave(now time.Time) {
	if r.Visible() {
		r.Prev, r.State, r.UpdatedAt = r.State, ShareRemoved, now
	}
}

// TakeOut is the sender taking the copy back from this person alone.
func (r *Recipient) TakeOut(now time.Time) {
	if r.State != ShareTakenOut {
		r.State, r.Prev, r.UpdatedAt = ShareTakenOut, "", now
	}
}

// Undo puts the share back as it was before the last answer.
func (r *Recipient) Undo(now time.Time) error {
	if r.Prev == "" {
		return kernel.Conflict("there is nothing to undo on this share")
	}
	r.State, r.Prev, r.UpdatedAt = r.Prev, "", now
	return nil
}

// AcceptRequest is Always accept reaching a share already here: a waiting
// request is accepted, which Undo puts back, and the sender sees it as sent.
func (r *Recipient) AcceptRequest(now time.Time) {
	r.Delivered = true
	if r.State == ShareRequest {
		r.Prev, r.State, r.UpdatedAt = r.State, ShareAccepted, now
	}
}

// Hide makes the share disappear for the person, as blocking its sender
// does; Undo brings it back.
func (r *Recipient) Hide(now time.Time) {
	if r.Visible() {
		r.Prev, r.State, r.UpdatedAt = r.State, ShareBlocked, now
	}
}

// Unhide brings back a share a block hid, as lifting the block does.
func (r *Recipient) Unhide(now time.Time) {
	if r.State == ShareBlocked && (r.Prev == ShareRequest || r.Prev == ShareAccepted) {
		r.State, r.Prev, r.UpdatedAt = r.Prev, "", now
	}
}

// LastDecision is the decision that repeats the person's latest answer among
// rs: accept once, decline, or "" when they gave none or removed it since, so
// what is sent anew asks again. A block says nothing here: it holds for the
// sender, for as long as it stands.
func LastDecision(rs []Recipient) string {
	decision, last, answered := "", time.Time{}, false
	for i := range rs {
		r := &rs[i]
		var d string
		switch {
		case r.State == ShareAccepted:
			d = ShareAcceptOnce
		case r.State == ShareDeclined && r.Prev != "": // not one dropped on arrival
			d = ShareDecline
		case r.State == ShareRemoved:
		default:
			continue
		}
		if !answered || r.UpdatedAt.After(last) || r.UpdatedAt.Equal(last) && d == ShareDecline {
			decision, last, answered = d, r.UpdatedAt, true
		}
	}
	return decision
}

// Open records that the person opened it.
func (r *Recipient) Open(now time.Time) {
	if r.OpenedAt.IsZero() {
		r.OpenedAt = now
	}
}
