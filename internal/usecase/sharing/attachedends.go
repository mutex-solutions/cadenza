package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AttachedRepo ends what a person's replies let agents read.
type AttachedRepo interface {
	// StopWaitingComments leaves picked-up comments and all answers alone.
	StopWaitingComments(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID) error
	// DeleteAttachedBy takes away what the person's replies on the artifact
	// gave agents and nobody else's reply did, and returns those grants.
	DeleteAttachedBy(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID) ([]permissiondomain.Grant, error)
}

// Leaving or being removed also ends read requests. A downgrade to View
// only ends what the member attached, not their agents' right to ask.
func closeMembership(ctx context.Context, r Repo, rec *recorder, p SharePerson, by library.TraceActor, now time.Time) error {
	member := library.MemberAccess{Owner: p.Owner, ArtifactID: p.ArtifactID, Person: p.Person}
	if err := member.EndRequests(ctx, r, rec.batch, now); err != nil {
		return err
	}
	if err := r.StopWaitingComments(ctx, p.Owner, p.ArtifactID, p.Person); err != nil {
		return err
	}
	return closeAttached(ctx, r, rec, p, by, now)
}

// closeAttached goes with every end of a person's access, and of their Can
// edit, in its transaction:
// what they attached on the artifact opened something of the owner's to an
// agent, and that ends with their own access. by is who ended it.
func closeAttached(ctx context.Context, r Repo, rec *recorder, p SharePerson, by library.TraceActor, now time.Time) error {
	grants, err := r.DeleteAttachedBy(ctx, p.Owner, p.ArtifactID, p.Person)
	if err != nil {
		return err
	}
	for i := range grants {
		g := &grants[i]
		if err := rec.add(ctx, g.Owner, eventlogdomain.EventAccessRevoked, g.ArtifactID, g.ID, now); err != nil {
			return err
		}
		l, _ := librarydomain.AccessLine(eventlogdomain.Event{Owner: g.Owner, Kind: eventlogdomain.EventAccessRevoked, ThreadID: g.ArtifactID, RefID: g.ID, At: now})
		l.By = by
		if err := library.WriteTrace(ctx, r, l); err != nil {
			return err
		}
	}
	return nil
}
