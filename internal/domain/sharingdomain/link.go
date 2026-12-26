package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Limits of an artifact that is opened to other people.
const (
	// MaxShareLinks is how many links one artifact has at a time.
	MaxShareLinks = 20
)

// ShareLinkTTL is how long a link lets people in when its owner names no end.
const ShareLinkTTL = 7 * 24 * time.Hour

// What a link of the owner's does now.
const (
	ShareLinkOpen  = "open"
	ShareLinkUsed  = "used" // for one person, and somebody accepted it
	ShareLinkOff   = "off"
	ShareLinkEnded = "ended"
	// ShareLinkTakenDown: an admin took it down after a report.
	ShareLinkTakenDown = "taken_down"
)

// ShareLink lets people into an artifact: whoever signs in and accepts it. It
// only stops newcomers: switching it off, its end, a new address and deleting
// it put nobody out.
type ShareLink struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	Name       string
	Role       string // librarydomain.RoleEdit or RoleView
	OnePerson  bool
	// TokenHash is the fingerprint of the token in the address, to find the
	// link by; Sealed is the token itself, for its owner to copy again.
	TokenHash, Sealed string
	// SentToSealed is the address the link was emailed to, "" for none: only
	// the account with that confirmed address may accept it.
	SentToSealed string
	Page         Page // its end and its switch
	DeletedAt    time.Time
	// UsedBy and UsedAt are who accepted a link for one person, and when.
	UsedBy    kernel.OwnerID
	UsedAt    time.Time
	CreatedAt time.Time
}

// State is ShareLinkOpen, or why the link lets nobody new in.
func (l *ShareLink) State(now time.Time) string {
	switch {
	case !l.Page.OffAt.IsZero():
		return ShareLinkOff
	case l.Page.Ended(now):
		return ShareLinkEnded
	case l.OnePerson && !l.UsedAt.IsZero():
		return ShareLinkUsed
	}
	return ShareLinkOpen
}

// Renew gives the link another token. Nobody has used it.
func (l *ShareLink) Renew(tokenHash, sealed string) {
	l.TokenHash, l.Sealed, l.UsedBy, l.UsedAt = tokenHash, sealed, "", time.Time{}
}

// CheckShareRole refuses a role nobody can be given.
func CheckShareRole(role string) error {
	if role != librarydomain.RoleView && role != librarydomain.RoleEdit {
		return kernel.Invalid("role %q is not view or edit", role)
	}
	return nil
}
