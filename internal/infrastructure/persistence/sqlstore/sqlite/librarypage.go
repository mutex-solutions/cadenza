package sqlite

// This file is the source of postgres/librarypage.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// LibraryPage reads one page of the library on the read pool, merging the
// copies accepted by the owner as Shared with you rows.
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
			&read, &r.MachineName, &r.Agent, &r.Repo, &r.Posts, &r.OpenQuestions, &r.Author, &r.Kind, &r.Unpublished, &r.Thread.Summary,
			&r.Starred, &r.NeedsYou); err != nil {
			return nil, wrap(err, "read library row")
		}
		r.Owner, r.CreatedAt, r.UpdatedAt, r.ReadAt = kernel.OwnerID(ownerID), tm(created), tm(updated), tm(read)
		out = append(out, r)
	}
	if err := wrap(rows.Err(), "list library"); err != nil {
		return nil, err
	}
	if !couldHaveShares(q.Filter) {
		return out, nil
	}
	shares, err := a.sharedRowsForPage(ctx, owner, q)
	if err != nil {
		return nil, err
	}
	for _, r := range shares {
		if sharedRowMatches(q.Filter, r) && afterCursor(q.After, r) {
			out = append(out, r)
		}
	}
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
	return out, nil
}

// LibraryCounts counts the library per machine and author on the read pool,
// including the copies accepted by the owner as Shared with you rows.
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
	if err := wrap(rows.Err(), "count library"); err != nil {
		return nil, err
	}
	total, err := a.q.CountAcceptedShares(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "count accepted shares")
	}
	matching := 0
	if couldHaveShares(f) {
		matching = int(total)
		if len(f.Words) > 0 {
			shares, err := a.shareRows(ctx, owner, nil, maxSharedRows)
			if err != nil {
				return nil, err
			}
			matching = 0
			for _, r := range shares {
				if sharedRowMatches(f, r) {
					matching++
				}
			}
		}
	}
	if total > 0 {
		out = append(out, library.CountRow{Author: permissiondomain.AuthorShared, Total: int(total), Matching: matching})
	}
	return out, nil
}

// maxSharedRows bounds the shared rows read for a word-filtered page or count.
const maxSharedRows = 1000

// sharedRowsForPage reads accepted copies for one page. Without search
// words the SQL LIMIT is the page bound; with words it reads bounded batches
// until it has enough matching rows, so newer non-matches do not hide an
// older match.
func (a libraryStore) sharedRowsForPage(ctx context.Context, owner kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	if len(q.Filter.Words) == 0 {
		return a.shareRows(ctx, owner, q.After, q.Limit)
	}
	out := make([]library.PageRow, 0, q.Limit)
	cursor, read := q.After, 0
	for read < maxSharedRows {
		batch := min(q.Limit, maxSharedRows-read)
		rows, err := a.shareRows(ctx, owner, cursor, batch)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if sharedRowMatches(q.Filter, r) {
				out = append(out, r)
				if len(out) == q.Limit {
					return out, nil
				}
			}
		}
		read += len(rows)
		if len(rows) < batch {
			break
		}
		last := rows[len(rows)-1]
		cursor = &library.Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}
	}
	return out, nil
}

// shareRows are the copies accepted by owner, as Shared with you rows,
// reading only the fields a row shows.
func (a libraryStore) shareRows(ctx context.Context, owner kernel.OwnerID, after *library.Cursor, limit int) ([]library.PageRow, error) {
	query, args := sqlstore.SharedPageSQL(dialect, string(owner), after, limit)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list accepted shares")
	}
	defer rows.Close()
	out := make([]library.PageRow, 0, limit)
	for rows.Next() {
		var id, slug, title, kind, author string
		var version, created, updated int64
		if err := rows.Scan(&id, &slug, &title, &kind, &author, &version, &created, &updated); err != nil {
			return nil, wrap(err, "read accepted share")
		}
		if version < 1 {
			version = 1
		}
		if kind == "" {
			kind = librarydomain.KindPost
		}
		out = append(out, library.PageRow{ThreadRow: library.ThreadRow{
			Thread: library.Thread{ID: id, Owner: owner, Author: permissiondomain.AuthorShared, Kind: kind, Title: title,
				Status: librarydomain.ThreadActive, NextSeq: int(version) + 1, CreatedAt: tm(created), UpdatedAt: tm(updated),
				ReadAt: tm(updated)},
			Agent: author, Posts: int(version)}, SharedSlug: slug})
	}
	return out, wrap(rows.Err(), "list accepted shares")
}

// couldHaveShares reports whether a filter can keep an accepted share.
func couldHaveShares(f library.Filter) bool {
	if f.NeedsYou || f.Starred || f.MachineID != "" || f.SessionID != "" || len(f.Also) > 0 {
		return false
	}
	return f.Who == "" || f.Who == librarydomain.WhoAll || f.Who == librarydomain.WhoShared
}

// sharedRowMatches applies the filter to a Shared with you row. Shares are
// not public copies, grants, approved work, starred or waiting on the owner;
// search matches their title.
func sharedRowMatches(f library.Filter, r library.PageRow) bool {
	if f.NeedsYou || f.Starred || f.MachineID != "" || f.SessionID != "" || len(f.Also) > 0 {
		return false
	}
	if f.Who != "" && f.Who != librarydomain.WhoAll && f.Who != librarydomain.WhoShared {
		return false
	}
	for _, w := range f.Words {
		if !titleHasWord(r.Title, w) {
			return false
		}
	}
	return true
}

// titleHasWord reports whether a title has a word starting with w.
func titleHasWord(title, w string) bool {
	for _, tok := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if strings.HasPrefix(tok, w) {
			return true
		}
	}
	return false
}

// afterCursor reports whether r comes after the page cursor (newest first).
func afterCursor(c *library.Cursor, r library.PageRow) bool {
	if c == nil {
		return true
	}
	ms := kernel.Millis(r.UpdatedAt)
	return ms < c.UpdatedAt || (ms == c.UpdatedAt && r.ID < c.ID)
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

// LibraryRowFacts reads what the rows say about each of ids, one statement
// per fact for the whole page (see library.RowFacts).
func (a libraryStore) LibraryRowFacts(ctx context.Context, owner kernel.OwnerID, ids []string,
	now time.Time) (map[string]library.RowFacts, error) {
	out := make(map[string]library.RowFacts, len(ids))
	level, err := a.GetLevel(ctx, owner)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = library.RowFacts{Level: int(level)}
	}
	edit := func(id string, f func(*library.RowFacts)) {
		x := out[id]
		f(&x)
		out[id] = x
	}
	in := sqlstore.Placeholders(dialect, 2, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, string(owner))
	for _, id := range ids {
		args = append(args, id)
	}
	for _, q := range rowFactQueries(in, len(ids)+2) {
		qargs := args
		if q.now {
			qargs = append(append([]any(nil), args...), ms(now))
		}
		if err := a.scanFacts(ctx, q.sql, qargs, q.scan, edit); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// rowFactQuery is one fact's statement and how a row of it changes the facts.
type rowFactQuery struct {
	sql  string
	now  bool // takes now as its last argument
	scan func(cols []string, f *library.RowFacts) error
}

func (a libraryStore) scanFacts(ctx context.Context, query string, args []any,
	apply func([]string, *library.RowFacts) error, edit func(string, func(*library.RowFacts))) error {
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return wrap(err, "read library row facts")
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		if n == 0 {
			cols, _ := rows.Columns()
			n = len(cols)
		}
		vals := make([]string, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return wrap(err, "read library row fact")
		}
		var ferr error
		edit(vals[0], func(f *library.RowFacts) { ferr = apply(vals[1:], f) })
		if ferr != nil {
			return ferr
		}
	}
	return wrap(rows.Err(), "read library row facts")
}

// rowFactQueries are the row facts' statements; in is the IN list of
// artifact ids after the owner ($1), and nowArg the placeholder number of now.
func rowFactQueries(in string, nowArg int) []rowFactQuery {
	now := sqlstore.Placeholders(dialect, nowArg, 1)
	owner := sqlstore.Placeholders(dialect, 1, 1)
	return []rowFactQuery{
		{sql: `SELECT p.thread_id, a.template, a.file FROM posts p JOIN attachments a ON a.post_id = p.id
WHERE p.owner_id = ` + owner + ` AND p.thread_id IN (` + in + `)
AND p.seq = (SELECT MAX(p2.seq) FROM posts p2 WHERE p2.thread_id = p.thread_id)
ORDER BY p.thread_id, a.idx`, scan: func(c []string, f *library.RowFacts) error {
			if f.Template == "" {
				f.Template = c[0]
			}
			ref, err := fromJSON[*media.FileRef](c[1])
			if err != nil {
				return kernel.Internal(err, "decode attachment file")
			}
			if ref != nil {
				f.Files = append(f.Files, *ref)
			}
			return nil
		}},
		{sql: `SELECT aa.artifact_id, aa.rule, COALESCE(m.name, ''), CAST(aa.hidden AS TEXT) FROM artifact_access aa
LEFT JOIN machines m ON m.id = aa.machine_id
WHERE aa.owner_id = ` + owner + ` AND aa.artifact_id IN (` + in + `)`, scan: func(c []string, f *library.RowFacts) error {
			f.Rule, f.RuleMachine, f.Hidden = c[0], c[1], c[2] != "0" && c[2] != "false"
			return nil
		}},
		{sql: `SELECT g.artifact_id, COALESCE(s.agent, ''), COALESCE(m.name, '') FROM grants g
LEFT JOIN agent_sessions s ON g.scope = '` + permissiondomain.ScopeSession + `' AND s.id = g.subject_id
LEFT JOIN machines m ON g.scope = '` + permissiondomain.ScopeMachine + `' AND m.id = g.subject_id
WHERE g.owner_id = ` + owner + ` AND g.artifact_id IN (` + in + `) ORDER BY g.created_at, g.id`,
			scan: func(c []string, f *library.RowFacts) error {
				f.Grants = append(f.Grants, library.Grantee{Agent: c[0], Machine: c[1]})
				return nil
			}},
		{sql: `SELECT artifact_id, audience, host_id, sent_by, CAST(created_at AS TEXT) FROM sent_copies
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `) AND removed_at IS NULL ORDER BY created_at, id`,
			scan: func(c []string, f *library.RowFacts) error {
				if c[0] == sharingdomain.AudiencePublic || c[1] != "" {
					f.Public = true
				}
				if c[2] != "" {
					at, err := strconv.ParseInt(c[3], 10, 64)
					if err != nil {
						return kernel.Internal(err, "read copy time")
					}
					f.PublishedBy, f.PublishedAt = c[2], tm(at)
				}
				return nil
			}},
		{now: true, sql: `SELECT ar.artifact_id, COALESCE(s.agent, '') FROM access_requests ar
LEFT JOIN agent_sessions s ON s.id = ar.session_id
WHERE ar.owner_id = ` + owner + ` AND ar.artifact_id IN (` + in + `) AND ar.status = '` + permissiondomain.RequestOpen + `'
AND ar.expires_at > ` + now + ` ORDER BY ar.created_at, ar.id`, scan: func(c []string, f *library.RowFacts) error {
			if f.WantsRead == "" {
				f.WantsRead = c[0]
			}
			return nil
		}},
		{sql: `SELECT artifact_id, agent FROM publish_requests
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `) AND status = '` + sharingdomain.RequestOpen + `'
ORDER BY created_at, id`, scan: func(c []string, f *library.RowFacts) error {
			if f.WantsPublish == "" {
				f.WantsPublish = c[0]
			}
			return nil
		}},
	}
}
