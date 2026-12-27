package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// byName is where person stands with the artifact as far as the owner knows it
// by their @name: the zero SharePerson for somebody they only invited, or took
// an invitation back from, by an address. Whatever the owner or their agents
// read about a @name goes by this, or it would tell whose address that is.
func byName(ctx context.Context, r Repo, artifactID string, person kernel.OwnerID) (SharePerson, error) {
	p, err := r.GetSharePerson(ctx, artifactID, person)
	if kernel.Is(err, kernel.KindNotFound) {
		return SharePerson{}, nil
	}
	if err != nil {
		return SharePerson{}, err
	}
	switch {
	case p.mailed() && p.State == librarydomain.ShareRemoved:
		// They were in by it, and on the list by name, if they used its link.
		l, err := r.GetMailedLink(ctx, p.LinkID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) || err == nil && l.UsedBy == person {
			return p, err
		}
		return SharePerson{}, nil
	case p.mailed() && (p.State == librarydomain.ShareInvited || p.State == librarydomain.ShareDeclined):
		return SharePerson{}, nil
	}
	return p, nil
}
