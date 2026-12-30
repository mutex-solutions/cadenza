package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func (r *repo) EndMailedShares(ctx context.Context, email string, at time.Time) ([]account.EndedShare, error) {
	people, err := r.q.EndMailedPeople(ctx, db.EndMailedPeopleParams{Now: ms(at), Email: email})
	r.returned(err, len(people))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "end invitations to artifacts")
	}
	copies, err := r.q.EndMailedCopies(ctx, db.EndMailedCopiesParams{Now: ms(at), Email: email})
	r.returned(err, len(copies))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "end invitations to copies")
	}
	pages, err := r.q.EndMailedPages(ctx, db.EndMailedPagesParams{Now: ms(at), Email: email})
	r.returned(err, len(pages))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "end invitations to pages")
	}
	out := make([]account.EndedShare, 0, len(people)+len(copies)+len(pages))
	for _, p := range people {
		out = append(out, account.EndedShare{Person: kernel.OwnerID(p.PersonID), ID: p.ArtifactID})
	}
	for _, c := range copies {
		out = append(out, account.EndedShare{Person: kernel.OwnerID(c.PersonID), ID: c.CopyID})
	}
	for _, p := range pages {
		out = append(out, account.EndedShare{Person: kernel.OwnerID(p.PersonID), ID: p.CopyID})
	}
	return out, nil
}
