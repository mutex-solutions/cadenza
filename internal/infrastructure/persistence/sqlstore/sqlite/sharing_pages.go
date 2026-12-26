package sqlite

// This file is the source of postgres/sharing_pages.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func fromPageReader(x db.SharedPage) sharingdomain.Recipient {
	return sharingdomain.Recipient{CopyID: x.CopyID, Person: kernel.OwnerID(x.PersonID), State: x.State, Prev: x.PrevState,
		CreatedAt: tm(x.CreatedAt), UpdatedAt: tm(x.UpdatedAt), Page: true, ToldAt: openedAt(x.ToldAt)}
}

func fromPageReaders(rows []db.SharedPage) []sharingdomain.Recipient {
	out := make([]sharingdomain.Recipient, 0, len(rows))
	for _, x := range rows {
		out = append(out, fromPageReader(x))
	}
	return out
}

func (r *repo) SavePageReader(ctx context.Context, from kernel.OwnerID, rc *sharingdomain.Recipient) error {
	return wrap(r.q.SavePageReader(ctx, db.SavePageReaderParams{CopyID: rc.CopyID, PersonID: string(rc.Person), FromID: string(from),
		State: rc.State, PrevState: rc.Prev, CreatedAt: ms(rc.CreatedAt), UpdatedAt: ms(rc.UpdatedAt)}), "record who was told about a page")
}

func (r *repo) GetPageReader(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error) {
	x, err := r.q.GetPageReader(ctx, db.GetPageReaderParams{CopyID: copyID, PersonID: string(person)})
	if err := notFound(err, "page"); err != nil {
		return nil, err
	}
	out := fromPageReader(x)
	return &out, nil
}

func (r *repo) updatePageReader(ctx context.Context, rc *sharingdomain.Recipient) error {
	return wrap(r.q.UpdatePageReader(ctx, db.UpdatePageReaderParams{State: rc.State, PrevState: rc.Prev, UpdatedAt: ms(rc.UpdatedAt),
		CopyID: rc.CopyID, PersonID: string(rc.Person)}), "update where a page stands for its reader")
}

func (r *repo) TellByHandle(ctx context.Context, copyID string, person kernel.OwnerID, at time.Time) error {
	return wrap(r.q.TellByHandle(ctx, db.TellByHandleParams{ToldAt: ms(at), CopyID: copyID, PersonID: string(person)}), "record who was told about a page")
}

func (r *repo) CountToldSince(ctx context.Context, from kernel.OwnerID, since time.Time) (int, error) {
	people, err := r.q.CountToldSince(ctx, db.CountToldSinceParams{FromID: string(from), Since: ms(since)})
	if err != nil {
		return 0, wrap(err, "count who was told about pages")
	}
	invites, err := r.q.CountPageInvitesSince(ctx, db.CountPageInvitesSinceParams{SenderID: string(from), Since: ms(since)})
	return int(people + invites), wrap(err, "count invites to pages")
}

func (r *repo) pagesFrom(ctx context.Context, person, sender kernel.OwnerID) ([]sharing.Received, error) {
	rows, err := r.q.ListPagesFrom(ctx, db.ListPagesFromParams{PersonID: string(person), FromID: string(sender)})
	out := make([]sharing.Received, 0, len(rows))
	for _, rc := range fromPageReaders(rows) {
		out = append(out, sharing.Received{Recipient: rc})
	}
	return out, wrap(err, "list pages a person was told about")
}
