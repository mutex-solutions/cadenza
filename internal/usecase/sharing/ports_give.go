package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MailedLink is the link in the email about an artifact somebody was given: for
// one person, the account whose confirmed address it was sent to.
type MailedLink struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	Role       string
	TokenHash  string
	// AddressSealed is the link's token and SentToSealed the email address, both
	// sealed for the link's id.
	AddressSealed, SentToSealed string
	EndsAt                      time.Time
	// Closed says that the link was switched off or deleted.
	Closed bool
	// UsedBy is who came in by it, "" for an account that is gone; nobody did
	// while UsedAt is zero.
	UsedBy    kernel.OwnerID
	UsedAt    time.Time
	CreatedAt time.Time
}

// waits reports whether the person can still come in by the link.
func (l *MailedLink) waits(now time.Time) bool {
	return l.UsedAt.IsZero() && l.open(now)
}

func (l *MailedLink) open(now time.Time) bool {
	return !l.Closed && (l.EndsAt.IsZero() || now.Before(l.EndsAt))
}

// leadsBack reports whether person came in by the link and may do so again
// after they left, as with a link for one person (linkOpen).
func (l *MailedLink) leadsBack(person kernel.OwnerID, now time.Time) bool {
	return person != "" && l.UsedBy == person && l.open(now)
}

// GiveRepo stores what the owner gives by name and what the person answers.
type GiveRepo interface {
	// GetSharePerson is where person stands with an artifact, whatever the
	// state; MayAnswer and library.Members.SharedReach say what they may do.
	GetSharePerson(ctx context.Context, artifactID string, person kernel.OwnerID) (SharePerson, error)
	// PutSharePerson stores the whole row, over a removed one too: only for
	// what the owner gives by name and for the person's own answers.
	PutSharePerson(ctx context.Context, p SharePerson) error
	// MayAnswer reports whether person is invited and nothing closes the
	// artifact to them. It doesn't look at the invitation's end.
	MayAnswer(ctx context.Context, person kernel.OwnerID, artifactID string) (bool, error)

	CreateMailedLink(ctx context.Context, l MailedLink) error
	GetMailedLink(ctx context.Context, id string) (MailedLink, error)
	// ListMailedLinks lists an artifact's links that were not deleted, the
	// first sent first.
	ListMailedLinks(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]MailedLink, error)
	// SetMailedLinkRole changes what a mailed link lets the person do.
	SetMailedLinkRole(ctx context.Context, id, role string) error
	// CloseMailedLink deletes a mailed link: it lets nobody in any more.
	CloseMailedLink(ctx context.Context, id string, at time.Time) error
	// UseMailedLink records who came in by a link; the first stays.
	UseMailedLink(ctx context.Context, id string, by kernel.OwnerID, at time.Time) error
}
