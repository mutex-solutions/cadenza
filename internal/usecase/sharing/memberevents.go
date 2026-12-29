package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// tellMember appends the event that has a person's apps read again what they
// may open, after where they stand with an artifact changed. It is the same
// for a removal, a block and a new role, and it never pushes: nobody is told
// that they were removed.
func tellMember(ctx context.Context, rec *recorder, p SharePerson, now time.Time) error {
	// Only a join names the artifact as both thread and ref. A refresh
	// needs just the ref, even if it happens in the same millisecond.
	return rec.add(ctx, p.Person, eventlogdomain.EventSharedChanged, "", p.ArtifactID, now)
}

// CameIn is the person who came to the artifact at the time of an
// event and whether they used a link; not found when that is not what the event says (they left, or their
// role changed) or they can't open it now.
func (s *Service) CameIn(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID, at time.Time) (library.Who, bool, error) {
	rows, err := s.d.Store.ListSharePeople(ctx, owner, artifactID)
	if err != nil {
		return library.Who{}, false, err
	}
	for i := range rows {
		p := &rows[i]
		if p.Person == person && p.State == librarydomain.ShareIn && !p.Closed && kernel.Millis(p.AcceptedAt) == kernel.Millis(at) {
			name, err := s.NameOf(ctx, owner, person)
			return name, p.CameBy == CameByLink, err
		}
	}
	return library.Who{}, false, kernel.NotFound("nobody came in")
}

// NameOf is how a notification to reader names a person: by the handle reader
// knows, also when it is written after a block and a new handle.
func (s *Service) NameOf(ctx context.Context, reader, person kernel.OwnerID) (library.Who, error) {
	p, err := s.profileFor(ctx, reader, person)
	return library.PersonWho(p.Label(), p.Handle), err
}
