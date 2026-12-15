package sharing

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Copy is a frozen version held on this server: a public copy another
// server (or this one) published, or a copy sent to a person here. Its
// original is elsewhere and never changes or deletes it (R27).
type Copy struct {
	ID       string
	Owner    kernel.OwnerID // the account that sent or published it here
	Slug     string         // the unguessable part of /p/<slug> and /s/<slug>
	Audience string
	Content  spec.CopyContent
	Origin   spec.CopyOrigin
	// SentBy is the agent that sent it with its owner's OK (R41).
	SentBy string
	// KeyID is the host key that made it, which alone may change it.
	KeyID     string
	CreatedAt time.Time
	UpdatedAt time.Time
	RemovedAt *time.Time
}

// NewCopy freezes content for an audience.
func NewCopy(owner kernel.OwnerID, audience string, c spec.CopyContent, o spec.CopyOrigin, now time.Time) (*Copy, error) {
	if audience != spec.AudiencePublic && audience != spec.AudiencePerson {
		return nil, kernel.Invalid("a copy is %q or %q, not %q", spec.AudiencePublic, spec.AudiencePerson, audience)
	}
	if err := checkContent(c); err != nil {
		return nil, err
	}
	return &Copy{ID: kernel.NewID("c"), Owner: owner, Slug: newSlug(), Audience: audience, Content: c, Origin: o,
		CreatedAt: now, UpdatedAt: now}, nil
}

// newSlug is 128 random bits, the unguessable part of a copy's link (ADR-0003).
func newSlug() string { return strings.TrimPrefix(kernel.NewID("x"), "x_") }

func checkContent(c spec.CopyContent) error {
	if err := kernel.CheckText("title", c.Title, 200); err != nil {
		return err
	}
	if c.Version < 1 {
		return kernel.Invalid("a copy holds a published version (1 or more), not %d", c.Version)
	}
	return nil
}

// Replace moves the copy to a newer version of its original (Update copy).
func (c *Copy) Replace(content spec.CopyContent, origin spec.CopyOrigin, now time.Time) error {
	if c.Removed() {
		return kernel.NotFound("copy %s was removed", c.ID).WithFix("publish a new copy")
	}
	if err := checkContent(content); err != nil {
		return err
	}
	c.Content, c.Origin, c.UpdatedAt = content, origin, now
	return nil
}

// Remove ends the copy: its link stops working.
func (c *Copy) Remove(now time.Time) {
	if c.RemovedAt == nil {
		c.RemovedAt = &now
	}
}

// Removed reports whether the copy was removed or taken back.
func (c *Copy) Removed() bool { return c.RemovedAt != nil }

// Recipient is one person a copy was sent to, and where it stands for
// them (R60–R61, R71).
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
	state := spec.ShareRequest
	switch {
	case d == Accept:
		state = spec.ShareAccepted
	case d == Drop && blocked:
		state = spec.ShareBlocked
	case d == Drop:
		state = spec.ShareDeclined
	}
	return &Recipient{CopyID: copyID, Person: person, State: state, CreatedAt: now, UpdatedAt: now}
}

// Visible reports whether the person sees the copy at all.
func (r *Recipient) Visible() bool {
	return r.State == spec.ShareRequest || r.State == spec.ShareAccepted
}

// Decide answers a share request (R61). Blocking also blocks the sender,
// which the service records.
func (r *Recipient) Decide(decision string, now time.Time) error {
	if r.State != spec.ShareRequest {
		return kernel.Conflict("this share was already answered").WithFix("use Undo to change your answer")
	}
	var next string
	switch decision {
	case spec.ShareAcceptOnce, spec.ShareAcceptAlways:
		next = spec.ShareAccepted
	case spec.ShareDecline:
		next = spec.ShareDeclined
	case spec.ShareBlock:
		next = spec.ShareBlocked
	default:
		return kernel.Invalid("unknown answer %q", decision).
			WithFix("use %q, %q, %q or %q", spec.ShareAcceptOnce, spec.ShareAcceptAlways, spec.ShareDecline, spec.ShareBlock)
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

// Hide makes the share disappear for the person, as blocking its sender
// does (R71); Undo brings it back.
func (r *Recipient) Hide(now time.Time) {
	if r.Visible() {
		r.Prev, r.State, r.UpdatedAt = r.State, spec.ShareBlocked, now
	}
}

// Open records that the person opened it.
func (r *Recipient) Open(now time.Time) {
	if r.OpenedAt.IsZero() {
		r.OpenedAt = now
	}
}
