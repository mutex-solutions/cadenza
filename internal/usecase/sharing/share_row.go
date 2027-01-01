// What the row of a person on an artifact says.

package sharing

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// open reports whether an invitation runs, also one the person said no to.
func (p *SharePerson) open(now time.Time) bool {
	return (p.State == librarydomain.ShareInvited || p.State == librarydomain.ShareDeclined) && (p.EndsAt.IsZero() || now.Before(p.EndsAt))
}

// saidNo reports whether the person declined. Removing them and giving it again
// doesn't ask a second time.
func (p *SharePerson) saidNo() bool {
	return (p.State == librarydomain.ShareDeclined || p.State == librarydomain.ShareRemoved) && !p.AcceptedAt.IsZero()
}

// mailed reports whether the owner sees the row as the address an email went
// to: who has that address shows only once they are in.
func (p *SharePerson) mailed() bool {
	return p.State != librarydomain.ShareIn && p.CameBy == CameByEmail && p.LinkID != ""
}

// asLink is the emailed invitation of a row that stands for one, for offered.
func (p *SharePerson) asLink() *MailedLink {
	if !p.mailed() {
		return &MailedLink{Closed: true}
	}
	return &MailedLink{Role: p.Role, EndsAt: p.EndsAt}
}

// shownByName reports whether the owner's list has a line for the row.
func (p *SharePerson) shownByName(now time.Time) bool {
	return p.State == librarydomain.ShareIn || p.open(now) && !p.mailed()
}
