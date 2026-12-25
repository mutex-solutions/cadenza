package sqlite

// This file is the source of postgres/librarypage.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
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
			&read, &r.MachineName, &r.Agent, &r.Repo, &r.Posts, &r.QuestionPosts, &r.OpenQuestions, &r.Author, &r.Kind, &r.Unpublished, &r.Thread.Summary,
			&r.ClientID, &r.ClientName, &r.Starred, &r.NeedsYou); err != nil {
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
	out = append(out, shares...)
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

// LibraryFound reads the places a search matched inside the page's artifacts,
// on the read pool.
func (a libraryStore) LibraryFound(ctx context.Context, owner kernel.OwnerID, ids, words []string) (map[string][]library.FoundPart, error) {
	out := map[string][]library.FoundPart{}
	if len(ids) == 0 || len(words) == 0 {
		return out, nil
	}
	query, args := sqlstore.LibraryFoundSQL(dialect, string(owner), ids, words)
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
	query, args := sqlstore.LibraryCountsSQL(dialect, string(owner), f)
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
	return out, nil
}

// LibrarySessionCounts counts each session's artifacts on the read pool.
func (a libraryStore) LibrarySessionCounts(ctx context.Context, owner kernel.OwnerID, ids []string, f library.Filter) ([]library.SessionCount, error) {
	query, args := sqlstore.LibrarySessionCountsSQL(dialect, string(owner), ids, f)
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
			if searchtext.StartsWords(r.title, f.Words) {
				n.Matching++
			}
			return true
		})
		return n, err
	}
	query, args := sqlstore.SharedCountSQL(dialect, string(owner))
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
		if !searchtext.StartsWords(r.title, q.Filter.Words) {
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
		Posts: int(r.posts)}, SharedSlug: r.slug}
}

// eachShare calls fn with the copies accepted by owner after the cursor,
// newest first, until fn returns false or there are no more. At most limit are
// read; 0 is all.
func (a libraryStore) eachShare(ctx context.Context, owner kernel.OwnerID, after *library.Cursor, limit int, fn func(sharedRow) bool) error {
	query, args := sqlstore.SharedPageSQL(dialect, string(owner), after, limit)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return wrap(err, "list accepted shares")
	}
	defer rows.Close()
	for rows.Next() {
		var r sharedRow
		if err := rows.Scan(&r.id, &r.slug, &r.title, &r.kind, &r.posts, &r.created, &r.updated, &r.total); err != nil {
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
	if f.NeedsYou || f.Starred || f.MachineID != "" || f.SessionID != "" || len(f.Also) > 0 {
		return false
	}
	return f.Who == "" || f.Who == librarydomain.WhoAll || f.Who == librarydomain.WhoShared
}

// LibraryPlaces lists the owner's machines, agents and repos.
func (a libraryStore) LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (librarydomain.Places, error) {
	rows, err := a.q.LibraryPlaces(ctx, string(owner))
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
	current, err := r.q.GetBlockNames(ctx, db.GetBlockNamesParams{OwnerID: string(p.Owner), ID: p.ThreadID})
	if err := notFound(err, "artifact"); err != nil {
		return err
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

// LibraryRowFacts reads what the rows say about each of ids in one
// statement for the whole page (see library.RowFacts): each fact is a
// branch of a UNION ALL, tagged with its kind and sorted within it.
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
	args := make([]any, 0, len(ids)+2)
	args = append(args, string(owner))
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, ms(now))
	rows, err := a.s.p.QueryContext(ctx, rowFactsSQL(len(ids)), args...)
	if err != nil {
		return nil, wrap(err, "read library row facts")
	}
	defer rows.Close()
	for rows.Next() {
		var kind int
		var id string
		var c [4]string
		var order int64
		var tie string
		if err := rows.Scan(&kind, &id, &c[0], &c[1], &c[2], &c[3], &order, &tie); err != nil {
			return nil, wrap(err, "read library row fact")
		}
		if kind < 0 || kind >= len(rowFactScans) {
			continue
		}
		f := out[id]
		if err := rowFactScans[kind](c, &f); err != nil {
			return nil, err
		}
		out[id] = f
	}
	return out, wrap(rows.Err(), "read library row facts")
}

// arg is the n-th argument by number ("?n" or "$n"), so one statement can
// use the owner and the ids in every branch.
func arg(n int) string {
	if dialect == sqlstore.Postgres {
		return "$" + strconv.Itoa(n)
	}
	return "?" + strconv.Itoa(n)
}

// rowFactsSQL is the row facts' statement for n ids: the owner is
// argument 1, the ids 2 to n+1 and now n+2. Every branch has the columns
// kind, artifact id, four text values and two sort keys.
func rowFactsSQL(n int) string {
	owner, now := arg(1), arg(n+2)
	list := make([]string, n)
	for i := range list {
		list[i] = arg(i + 2)
	}
	in := strings.Join(list, ", ")
	const empty = "CAST('' AS TEXT)"
	branches := []string{
		`SELECT 0, p.thread_id, CAST(a.template AS TEXT), CAST(a.file AS TEXT), ` + empty + `, ` + empty + `,
CAST(a.idx AS BIGINT), ` + empty + ` FROM posts p JOIN attachments a ON a.post_id = p.id
WHERE p.owner_id = ` + owner + ` AND p.thread_id IN (` + in + `)
AND p.seq = (SELECT MAX(p2.seq) FROM posts p2 WHERE p2.thread_id = p.thread_id)`,
		`SELECT 1, aa.artifact_id, CAST(aa.rule AS TEXT), CAST(COALESCE(m.name, '') AS TEXT), CAST(aa.hidden AS TEXT), ` + empty + `,
CAST(0 AS BIGINT), ` + empty + ` FROM artifact_access aa LEFT JOIN machines m ON m.id = aa.machine_id
WHERE aa.owner_id = ` + owner + ` AND aa.artifact_id IN (` + in + `)`,
		`SELECT 2, g.artifact_id, CAST(COALESCE(s.agent, '') AS TEXT), CAST(COALESCE(m.name, '') AS TEXT), ` + empty + `, ` + empty + `,
CAST(g.created_at AS BIGINT), CAST(g.id AS TEXT) FROM grants g
LEFT JOIN agent_sessions s ON g.scope = '` + permissiondomain.ScopeSession + `' AND s.id = g.subject_id
LEFT JOIN machines m ON g.scope = '` + permissiondomain.ScopeMachine + `' AND m.id = g.subject_id
WHERE g.owner_id = ` + owner + ` AND g.artifact_id IN (` + in + `)`,
		`SELECT 3, artifact_id, CAST(audience AS TEXT), CAST(host_id AS TEXT),
CAST(CASE WHEN host_id <> '' AND remote_id = '' THEN '' ELSE sent_by END AS TEXT), CAST(created_at AS TEXT),
CAST(created_at AS BIGINT), CAST(id AS TEXT) FROM sent_copies
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `) AND removed_at IS NULL`,
		`SELECT 4, ar.artifact_id, CAST(COALESCE(s.agent, '') AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(ar.created_at AS BIGINT), CAST(ar.id AS TEXT) FROM access_requests ar LEFT JOIN agent_sessions s ON s.id = ar.session_id
WHERE ar.owner_id = ` + owner + ` AND ar.artifact_id IN (` + in + `) AND ar.status = '` + permissiondomain.RequestOpen + `'
AND ar.expires_at > ` + now,
		`SELECT 5, artifact_id, CAST(agent AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(created_at AS BIGINT), CAST(id AS TEXT) FROM publish_requests
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `) AND status = '` + sharingdomain.RequestOpen + `'`,
		`SELECT 6, q.thread_id, CAST(COALESCE(s.agent, '') AS TEXT), CASE WHEN q.review THEN 'review' ELSE '' END, ` + empty + `, ` + empty + `,
CAST(q.created_at AS BIGINT), CAST(q.id AS TEXT) FROM questions q LEFT JOIN agent_sessions s ON s.id = q.session_id
WHERE q.owner_id = ` + owner + ` AND q.thread_id IN (` + in + `) AND q.status = '` + librarydomain.QuestionOpen + `'`,
		`SELECT 7, artifact_id, CAST(agent AS TEXT), CAST(archived_at AS TEXT), ` + empty + `, ` + empty + `,
CAST(archived_at AS BIGINT), ` + empty + ` FROM agent_archives
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `)`,
	}
	return strings.Join(branches, "\nUNION ALL\n") + "\nORDER BY 1, 2, 7, 8"
}

// rowFactScans apply one row of each fact kind (rowFactsSQL) to the facts.
var rowFactScans = []func(c [4]string, f *library.RowFacts) error{
	func(c [4]string, f *library.RowFacts) error { // the latest post's attachments, in order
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
	},
	func(c [4]string, f *library.RowFacts) error { // the artifact's access rule
		f.Rule, f.RuleMachine, f.Hidden = c[0], c[1], c[2] != "0" && c[2] != "false"
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // grants, oldest first
		f.Grants = append(f.Grants, library.Grantee{Agent: c[0], Machine: c[1]})
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // copies, oldest first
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
	},
	func(c [4]string, f *library.RowFacts) error { // the first open read request
		if f.WantsRead == "" {
			f.WantsRead = c[0]
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the first open publish request
		if f.WantsPublish == "" {
			f.WantsPublish = c[0]
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // open questions, oldest first; a review goes before them
		review := c[1] != ""
		if f.AskedBy == "" || review && !f.WantsOK {
			f.AskedBy = c[0]
		}
		f.WantsOK = f.WantsOK || review
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the agent that archived it
		at, err := strconv.ParseInt(c[1], 10, 64)
		if err != nil {
			return kernel.Internal(err, "read archive time")
		}
		f.ArchivedBy, f.ArchivedAt = c[0], tm(at)
		return nil
	},
}
