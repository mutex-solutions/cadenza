package sqlite

// This file is the source of postgres/librarypage.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
)

// LibraryPage reads one page of the library on the read pool.
func (a libraryStore) LibraryPage(ctx context.Context, owner kernel.OwnerID, q library.PageQuery) ([]library.LibraryRow, error) {
	query, args := sqlstore.LibraryPageSQL(dialect, string(owner), q)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list library")
	}
	defer rows.Close()
	out := make([]library.LibraryRow, 0, q.Limit)
	for rows.Next() {
		var r library.LibraryRow
		var ownerID string
		var created, updated, read int64
		if err := rows.Scan(&r.ID, &ownerID, &r.SessionID, &r.MachineID, &r.Title, &r.Status, &r.NextSeq, &created, &updated,
			&read, &r.MachineName, &r.Agent, &r.Repo, &r.Posts, &r.OpenQuestions, &r.Author, &r.Starred, &r.NeedsYou); err != nil {
			return nil, wrap(err, "read library row")
		}
		r.Owner, r.CreatedAt, r.UpdatedAt, r.ReadAt = kernel.OwnerID(ownerID), tm(created), tm(updated), tm(read)
		out = append(out, r)
	}
	return out, wrap(rows.Err(), "list library")
}

// LibraryCounts counts the library per machine and author on the read pool.
func (a libraryStore) LibraryCounts(ctx context.Context, owner kernel.OwnerID, f library.Filter) ([]library.CountRow, error) {
	query, args := sqlstore.LibraryCountsSQL(dialect, string(owner), f)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "count library")
	}
	defer rows.Close()
	var out []library.CountRow
	for rows.Next() {
		var c library.CountRow
		if err := rows.Scan(&c.MachineID, &c.MachineName, &c.PairedAt, &c.Author, &c.Total, &c.NeedsYou, &c.Starred,
			&c.Matching, &c.MatchingNeedsYou); err != nil {
			return nil, wrap(err, "read library counts")
		}
		out = append(out, c)
	}
	return out, wrap(rows.Err(), "count library")
}

func (r *repo) AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error) {
	n, err := r.q.AddStar(ctx, db.AddStarParams{OwnerID: string(owner), ArtifactID: artifactID, CreatedAt: ms(at)})
	return n > 0, wrap(err, "add star")
}

func (r *repo) RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	n, err := r.q.RemoveStar(ctx, db.RemoveStarParams{OwnerID: string(owner), ArtifactID: artifactID})
	return n > 0, wrap(err, "remove star")
}
