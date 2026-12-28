package store

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// LibraryPage reads one page of the library on the read pool, merging the
// copies accepted by the owner and the artifacts opened to them as Shared
// with you rows.
func (a libraryStore) LibraryPage(ctx context.Context, owner kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	query, args := sqlstore.LibraryPageSQL(a.s.dialect, string(owner), q)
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
			&read, &r.MachineName, &r.Agent, &r.Repo, &r.Posts, &r.QuestionPosts, &r.OpenQuestions, &r.Author, &r.Kind, &r.Unpublished, &r.Thread.Summary,
			&r.ClientID, &r.ClientName, &r.Starred, &r.NeedsYou, &r.ReviewMentions); err != nil {
			return nil, wrap(err, "read library row")
		}
		r.NeedsYou = r.NeedsYou || r.ReviewMentions
		r.Owner, r.CreatedAt, r.UpdatedAt, r.ReadAt = kernel.OwnerID(ownerID), tm(created), tm(updated), tm(read)
		out = append(out, r)
	}
	if err := wrap(rows.Err(), "list library"); err != nil {
		return nil, err
	}
	if couldHaveShares(q.Filter) {
		shares, err := a.sharedRowsForPage(ctx, owner, q)
		if err != nil {
			return nil, err
		}
		out = append(out, shares...)
	}
	opened, err := a.originalRows(ctx, owner, q)
	if err != nil {
		return nil, err
	}
	out = append(out, opened...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		return a.ID > b.ID
	})
	if len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, a.drawingCopies(ctx, owner, out)
}

// LibraryFound reads the places a search matched inside the page's artifacts,
// on the read pool.
func (a libraryStore) LibraryFound(ctx context.Context, owner kernel.OwnerID, ids, words []string, originals ...library.OriginalKey) (map[string][]library.FoundPart, error) {
	out := map[string][]library.FoundPart{}
	if len(ids)+len(originals) == 0 || len(words) == 0 {
		return out, nil
	}
	query, args := sqlstore.LibraryFoundSQL(a.s.dialect, string(owner), ids, words, originals)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "read where the search matched")
	}
	defer rows.Close()
	for rows.Next() {
		var thread string
		var pos int64
		p := library.FoundPart{Matches: make([]bool, len(words))}
		dest := []any{&thread, &p.Kind, &p.Ref, &p.PageID, &p.PageTitle, &pos}
		for i := range p.Matches {
			dest = append(dest, &p.Matches[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, wrap(err, "read where the search matched")
		}
		out[thread] = append(out[thread], p)
	}
	return out, wrap(rows.Err(), "read where the search matched")
}

// SearchBehind tells whether the owner has artifacts whose text is not read yet.
func (a libraryStore) SearchBehind(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	behind, err := a.s.fill.Behind(ctx, owner)
	return behind, wrap(err, "see what search has read")
}

// LibraryCounts counts the library per machine and author on the read pool,
// including the copies accepted by the owner as Shared with you rows.
func (a libraryStore) LibraryCounts(ctx context.Context, owner kernel.OwnerID, f library.Filter) ([]library.CountRow, error) {
	query, args := sqlstore.LibraryCountsSQL(a.s.dialect, string(owner), f)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "count library")
	}
	defer rows.Close()
	var out []library.CountRow
	for rows.Next() {
		var c library.CountRow
		if err := rows.Scan(&c.MachineID, &c.MachineName, &c.PairedAt, &c.ClientName, &c.Author, &c.Total, &c.NeedsYou, &c.Starred,
			&c.Matching, &c.MatchingNeedsYou); err != nil {
			return nil, wrap(err, "read library counts")
		}
		out = append(out, c)
	}
	if err := wrap(rows.Err(), "count library"); err != nil {
		return nil, err
	}
	shares, err := a.countShares(ctx, owner, f)
	if err != nil {
		return nil, err
	}
	if shares.Total > 0 {
		out = append(out, library.CountRow{Author: permissiondomain.AuthorShared, Total: shares.Total, Matching: shares.Matching})
	}
	return a.countOriginals(ctx, owner, f, out)
}

// LibraryAgents names the agents with work in the library, on the read pool.
func (a libraryStore) LibraryAgents(ctx context.Context, owner kernel.OwnerID) ([]string, error) {
	agents, err := a.s.q.LibraryAgents(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list the agents of the library")
	}
	out := append(make([]string, 0, len(agents)), agents...)
	slices.Sort(out)
	return out, nil
}

// LibrarySessionCounts counts each session's artifacts on the read pool.
func (a libraryStore) LibrarySessionCounts(ctx context.Context, owner kernel.OwnerID, ids []string, f library.Filter) ([]library.SessionCount, error) {
	query, args := sqlstore.LibrarySessionCountsSQL(a.s.dialect, string(owner), ids, f)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "count sessions")
	}
	defer rows.Close()
	byID := make(map[string]library.SessionCount, len(ids))
	for rows.Next() {
		var c library.SessionCount
		if err := rows.Scan(&c.ID, &c.Total, &c.Unread, &c.NeedsYou); err != nil {
			return nil, wrap(err, "read session counts")
		}
		byID[c.ID] = c
	}
	out := make([]library.SessionCount, 0, len(byID))
	for _, id := range ids {
		if c, ok := byID[id]; ok {
			out = append(out, c)
		}
	}
	return out, wrap(rows.Err(), "count sessions")
}

// countShares counts the accepted copies, and those the filter keeps.
func (a libraryStore) countShares(ctx context.Context, owner kernel.OwnerID, f library.Filter) (library.ReceivedCount, error) {
	if n, known, err := f.Received.Wait(ctx); known || err != nil {
		return n, err
	}
	var n library.ReceivedCount
	if couldHaveShares(f) && len(f.Words) > 0 {
		err := a.eachShare(ctx, owner, nil, 0, func(r sharedRow) bool {
			n.Total++
			if searchtext.HasWords(r.title, f.Words) {
				n.Matching++
			}
			return true
		})
		return n, err
	}
	query, args := sqlstore.SharedCountSQL(a.s.dialect, string(owner))
	if err := a.s.p.QueryRowContext(ctx, query, args...).Scan(&n.Total); err != nil {
		return n, wrap(err, "count accepted shares")
	}
	if couldHaveShares(f) {
		n.Matching = n.Total
	}
	return n, nil
}

// sharedRowsForPage reads accepted copies for one page. A search goes on
// through all of them until it has enough, so newer non-matches do not hide an
// older match. When the filter asks for their count, the first page gives it:
// a search goes to the end for it.
func (a libraryStore) sharedRowsForPage(ctx context.Context, owner kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	var out []library.PageRow
	var n library.ReceivedCount
	count := q.Filter.Received != nil && q.After == nil
	search := len(q.Filter.Words) > 0
	limit := q.Limit
	if search {
		limit = 0
	}
	err := a.eachShare(ctx, owner, q.After, limit, func(r sharedRow) bool {
		if !search {
			n.Total, n.Matching = r.total, r.total
			out = append(out, r.pageRow(owner))
			return true
		}
		n.Total++
		if !searchtext.HasWords(r.title, q.Filter.Words) {
			return true
		}
		n.Matching++
		if len(out) < q.Limit {
			out = append(out, r.pageRow(owner))
		}
		return count || len(out) < q.Limit
	})
	if count && err == nil {
		q.Filter.Received.Total, q.Filter.Received.Matching, q.Filter.Received.Known = n.Total, n.Matching, true
	}
	return out, err
}

// sharedRow is what the library reads of a copy, and how many copies there
// are, which only a first page tells.
type sharedRow struct {
	id, slug, title, kind   string
	posts, created, updated int64
	from                    library.SharedBy
	total                   int
}

// pageRow is r as a Shared with you row.
func (r sharedRow) pageRow(owner kernel.OwnerID) library.PageRow {
	if r.posts < 1 {
		r.posts = 1
	}
	if r.kind == "" {
		r.kind = librarydomain.KindPost
	}
	return library.PageRow{ThreadRow: library.ThreadRow{
		Thread: library.Thread{ID: r.id, Owner: owner, Author: permissiondomain.AuthorShared, Kind: r.kind, Title: r.title,
			Status: librarydomain.ThreadActive, NextSeq: int(r.posts) + 1, CreatedAt: tm(r.created), UpdatedAt: tm(r.updated),
			ReadAt: tm(r.updated)},
		Posts: int(r.posts)}, SharedSlug: r.slug, From: &r.from}
}

// eachShare calls fn with the copies accepted by owner after the cursor,
// newest first, until fn returns false or there are no more. At most limit are
// read; 0 is all.
func (a libraryStore) eachShare(ctx context.Context, owner kernel.OwnerID, after *library.Cursor, limit int, fn func(sharedRow) bool) error {
	if a.s.dialect == sqlstore.SQLite && after == nil && limit > 0 {
		return a.firstCopies(ctx, owner, limit, fn)
	}
	return a.readShares(ctx, owner, after, limit, fn)
}

func (a libraryStore) readShares(ctx context.Context, owner kernel.OwnerID, after *library.Cursor, limit int, fn func(sharedRow) bool) error {
	query, args := sqlstore.SharedPageSQL(a.s.dialect, string(owner), after, limit)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return wrap(err, "list accepted shares")
	}
	defer rows.Close()
	for rows.Next() {
		var r sharedRow
		if err := rows.Scan(&r.id, &r.slug, &r.title, &r.kind, &r.posts, &r.created, &r.updated, &r.from.ID, &r.from.Handle, &r.from.Name, &r.total); err != nil {
			return wrap(err, "read accepted share")
		}
		if !fn(r) {
			return nil
		}
	}
	return wrap(rows.Err(), "list accepted shares")
}

// couldHaveShares reports whether a filter can keep an accepted share.
func couldHaveShares(f library.Filter) bool {
	if f.NeedsYou || f.Starred || f.MachineID != "" || f.SessionID != "" || f.Agent != "" || len(f.Also) > 0 {
		return false
	}
	return f.Who == "" || f.Who == librarydomain.WhoAll || f.Who == librarydomain.WhoShared
}

// LibraryPlaces lists the owner's machines, agents and repos.
func (a libraryStore) LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (librarydomain.Places, error) {
	rows, err := a.s.q.LibraryPlaces(ctx, string(owner))
	if err != nil {
		return librarydomain.Places{}, wrap(err, "list places")
	}
	var p librarydomain.Places
	agents, repos := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if r.Kind == "machine" {
			p.Machines = append(p.Machines, librarydomain.Place{ID: r.Value, Name: r.Name})
			continue
		}
		if agent := r.Value; !agents[agent] {
			agents[agent] = true
			p.Agents = append(p.Agents, agent)
		}
		if repo := r.Name; !repos[repo] {
			repos[repo] = true
			p.Repos = append(p.Repos, repo)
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
	// The first post in a newly inserted thread has no earlier names to merge.
	var current string
	if p.Seq != 1 || !sqlstore.FreshThread(r.write, p.ThreadID) {
		var err error
		current, err = r.q.GetBlockNames(ctx, db.GetBlockNamesParams{OwnerID: string(p.Owner), ID: p.ThreadID})
		if err := notFound(err, "artifact"); err != nil {
			return err
		}
	}
	names, changed := sqlstore.MergeBlockNames(current, sets)
	if !changed {
		return nil
	}
	return wrap(r.q.SetBlockNames(ctx, db.SetBlockNamesParams{OwnerID: string(p.Owner), ID: p.ThreadID, BlockNames: names,
		BlockWords: searchtext.Index(names)}), "save block names")
}

func (r *repo) AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error) {
	n, err := r.q.AddStar(ctx, db.AddStarParams{OwnerID: string(owner), ArtifactID: artifactID, CreatedAt: ms(at)})
	return n > 0, wrap(err, "add star")
}

func (r *repo) RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	n, err := r.q.RemoveStar(ctx, db.RemoveStarParams{OwnerID: string(owner), ArtifactID: artifactID})
	return n > 0, wrap(err, "remove star")
}
