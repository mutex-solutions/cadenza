package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// tellMember appends the event that has a person's apps read again what they
// may open, after where they stand with an artifact changed. It is the same
// for a removal, a block and a new role, and it never pushes: nobody is told
// that they were removed.
func tellMember(ctx context.Context, rec *recorder, p SharePerson, now time.Time) error {
	return rec.add(ctx, p.Person, eventlogdomain.EventSharedChanged, p.ArtifactID, p.ArtifactID, now)
}

// CameIn is the name of a person who came to the artifact at the time of an
// event; not found when that is not what the event says (they left, or their
// role changed) or they can't open it now.
func (s *Service) CameIn(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID, at time.Time) (string, error) {
	rows, err := s.d.Store.ListSharePeople(ctx, owner, artifactID)
	if err != nil {
		return "", err
	}
	for i := range rows {
		p := &rows[i]
		if p.Person == person && p.State == librarydomain.ShareIn && !p.Closed && kernel.Millis(p.AcceptedAt) == kernel.Millis(at) {
			return s.NameOf(ctx, person)
		}
	}
	return "", kernel.NotFound("nobody came in")
}

// NameOf is a person's name, or their handle when they have none.
func (s *Service) NameOf(ctx context.Context, person kernel.OwnerID) (string, error) {
	p, err := s.d.Store.GetProfile(ctx, person)
	return p.Label(), err
}
