// Only the most recent recipient's first page is kept. A cached row has
// no content beyond the list fields; current profiles and visibility checks
// still apply. The caller can sort or filter its own slice in place.

package store

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type sharedPage struct {
	person   kernel.OwnerID
	limit    int
	revision int64
	rows     []sharing.SharedRow
}

// ListShared reads on the read pool, outside any transaction.
func (a sharingStore) ListShared(ctx context.Context, person, from kernel.OwnerID, after *sharing.SharedCursor, limit int) ([]sharing.SharedRow, error) {
	first := from == "" && after == nil && limit > 0 && limit <= 1000
	if saved := a.s.shared.Load(); first && saved != nil && saved.person == person && saved.limit == limit {
		var current int64
		if err := a.s.p.QueryRowContext(ctx, sqlstore.SharedRevisionSQL).Scan(&current); err != nil {
			return nil, wrap(err, "check shared list revision")
		}
		if current == saved.revision {
			return slices.Clone(saved.rows), nil
		}
		a.s.shared.CompareAndSwap(saved, nil)
	}
	query, args := sqlstore.SharedInboxSQL(a.s.dialect, string(person), string(from), after, limit)
	rows, rev, err := a.listShared(ctx, false, query, args)
	if first && err == nil && len(rows) > 0 {
		a.s.shared.Store(&sharedPage{person: person, limit: limit, revision: rev, rows: slices.Clone(rows)})
	}
	return rows, err
}

// ListSharedPages reads on the read pool, outside any transaction.
func (a sharingStore) ListSharedPages(ctx context.Context, person, from kernel.OwnerID, after *sharing.SharedCursor, limit int) ([]sharing.SharedRow, error) {
	query, args := sqlstore.SharedPagesSQL(a.s.dialect, string(person), string(from), after, limit)
	rows, _, err := a.listShared(ctx, true, query, args)
	return rows, err
}

func (a sharingStore) listShared(ctx context.Context, pages bool, query string, args []any) ([]sharing.SharedRow, int64, error) {
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, wrap(err, "list shared with you")
	}
	defer rows.Close()
	var out []sharing.SharedRow
	var id, owner, slug, audience, title, kind, state string
	var version int
	var updated, ends, off, received, revision int64
	for rows.Next() {
		if err := rows.Scan(&id, &owner, &slug, &audience, &title, &kind, &version, &updated, &ends, &off, &state, &received, &revision); err != nil {
			return nil, 0, wrap(err, "read shared with you")
		}
		out = append(out, sharing.SharedRow{ID: id, Owner: kernel.OwnerID(owner), Slug: slug, Audience: audience,
			Title: title, Kind: kind, Version: version, State: state, UpdatedAt: tm(updated), ReceivedAt: tm(received), Page: toPage(ends, off), IsPage: pages})
	}
	return out, revision, wrap(rows.Err(), "list shared with you")
}
