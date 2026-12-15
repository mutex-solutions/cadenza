package sqlite

// This file is the source of postgres/librarypage.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// LibraryPage reads one page of the library on the read pool.
func (a libraryStore) LibraryPage(ctx context.Context, owner kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	query, args := sqlstore.LibraryPageSQL(dialect, string(owner), q)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list library")
	}
	defer rows.Close()
	out := make([]library.PageRow, 0, q.Limit)
	for rows.Next() {
		var r library.PageRow
		var ownerID string
		var created, updated, read int64
		if err := rows.Scan(&r.ID, &ownerID, &r.SessionID, &r.MachineID, &r.Title, &r.Status, &r.NextSeq, &created, &updated,
			&read, &r.MachineName, &r.Agent, &r.Repo, &r.Posts, &r.OpenQuestions, &r.Author, &r.Kind, &r.Unpublished, &r.Starred, &r.NeedsYou); err != nil {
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

// LibraryPlaces lists the owner's machines, agents and repos.
func (a libraryStore) LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (librarydomain.Places, error) {
	rows, err := a.q.LibraryPlaces(ctx, string(owner))
	if err != nil {
		return librarydomain.Places{}, wrap(err, "list places")
	}
	var p librarydomain.Places
	for _, r := range rows {
		switch r.Kind {
		case "machine":
			p.Machines = append(p.Machines, librarydomain.Place{ID: r.Value, Name: r.Name})
		case "agent":
			p.Agents = append(p.Agents, r.Value)
		default:
			p.Repos = append(p.Repos, r.Value)
		}
	}
	return p, nil
}

// addBlockNames adds a new post's block names to its thread, for search.
// Most posts repeat blocks their thread has: that costs one read and no write.
func (r *repo) addBlockNames(ctx context.Context, p *library.Post) error {
	sets := make([]string, 0, len(p.Attachments))
	for _, a := range p.Attachments {
		sets = append(sets, sqlstore.AttachmentNames(a))
	}
	current, err := r.q.GetBlockNames(ctx, db.GetBlockNamesParams{OwnerID: string(p.Owner), ID: p.ThreadID})
	if err := notFound(err, "thread"); err != nil {
		return err
	}
	names, changed := sqlstore.MergeBlockNames(current, sets)
	if !changed {
		return nil
	}
	return wrap(r.q.SetBlockNames(ctx, db.SetBlockNamesParams{OwnerID: string(p.Owner), ID: p.ThreadID, BlockNames: names}), "save block names")
}

func (r *repo) AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error) {
	n, err := r.q.AddStar(ctx, db.AddStarParams{OwnerID: string(owner), ArtifactID: artifactID, CreatedAt: ms(at)})
	return n > 0, wrap(err, "add star")
}

func (r *repo) RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	n, err := r.q.RemoveStar(ctx, db.RemoveStarParams{OwnerID: string(owner), ArtifactID: artifactID})
	return n > 0, wrap(err, "remove star")
}
