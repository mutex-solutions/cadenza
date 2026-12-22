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
	Prev      string
	OpenedAt  time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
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

// Undo puts the share back as it was before the last answer.
func (r *Recipient) Undo(now time.Time) error {
	if r.Prev == "" {
		return kernel.Conflict("there is nothing to undo on this share")
	}
	r.State, r.Prev, r.UpdatedAt = r.Prev, "", now
	return nil
}

// AcceptRequest accepts a waiting request, as Always accept does for the
// sender's other requests; Undo puts it back.
func (r *Recipient) AcceptRequest(now time.Time) {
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

// TakePlace makes r the copy the person sees instead of o, another copy of
// the same original: r is a request or accepted as o was, and o is hidden.
func (r *Recipient) TakePlace(o *Recipient, now time.Time) {
	if r.State != ShareAccepted {
		r.State, r.Prev = o.State, o.Prev
	}
	o.State, o.Prev = ShareReplaced, ""
	r.UpdatedAt, o.UpdatedAt = now, now
}

// Open records that the person opened it.
func (r *Recipient) Open(now time.Time) {
	if r.OpenedAt.IsZero() {
		r.OpenedAt = now
	}
}
