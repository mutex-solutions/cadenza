package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Dialect is where the two engines' SQL differs: placeholders and search.
type Dialect int

// The engines.
const (
	SQLite Dialect = iota
	Postgres
)

// The library page's facts about one artifact, as SQL over its row t. Each
// is the one place its rule is written, so the filter, the row flags and the
// counts cannot disagree. Facts that need arguments are sqlBuilder methods
// (library_facts_sql.go).
const (
	factAuthor   = `t.author`
	factApproved = `(t.status = '` + librarydomain.ThreadApproved + `')`
	// factUnread: changed since the owner last looked (library.Thread.Unread).
	factUnread = `(t.updated_at > t.read_at)`
	// factPublic: a public copy on a share host that was not removed.
	factPublic = `EXISTS (SELECT 1 FROM sent_copies sc WHERE sc.owner_id = t.owner_id AND sc.artifact_id = t.id
  AND sc.audience = '` + sharingdomain.AudiencePublic + `' AND sc.removed_at IS NULL)`
	// factShared: a copy accepted from someone else, shown as Shared with you.
	factShared = `(t.author = '` + permissiondomain.AuthorShared + `')`
)

// LibraryPageSQL is the query for one page of the library and its arguments.
// It selects the columns LibraryPage scans.
func LibraryPageSQL(d Dialect, owner string, q library.PageQuery) (string, []any) {
	b := &sqlBuilder{d: d}
	// Arguments follow their marks: the selected star flag, then the conditions.
	cols := `SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at,
  t.read_at, COALESCE(m.name, ''), COALESCE(s.agent, ''), COALESCE(s.repo, ''), t.post_count, t.question_posts, t.open_questions,
  ` + factAuthor + `, t.kind, t.unpublished, t.summary, t.client_id, t.client_name, ` + boolean(b.starred(owner)) + `, ` + boolean(b.needsYou(owner, q.Filter.Now))
	where := b.base(owner, q.Filter.Archived) + b.filter(owner, q.Filter)
	if q.After != nil {
		where += " AND (t.updated_at < " + b.arg(q.After.UpdatedAt) + " OR (t.updated_at = " + b.arg(q.After.UpdatedAt) +
			" AND " + b.byteOrder("t.id") + " < " + b.byteOrderArg(q.After.ID) + "))"
	}
	sql := cols + `
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE ` + where + `
ORDER BY t.updated_at DESC, ` + b.byteOrder("t.id") + ` DESC
LIMIT ` + b.arg(q.Limit)
	return b.finish(sql), b.args
}

// LibraryCountsSQL is the query that counts the library per machine, client
// and author, with and without the filter. The whole library is one pass
// over the owner's rows, in machine order on an index that holds every
// column it reads; with a filter, the matching rows are a second pass. Each
// pass is grouped on its own and the machines joined to the groups, not the rows;
// the caller adds up the rows of the same group (library.FoldCounts). It
// runs as its own statement, not with LibraryPageSQL in one snapshot (see
// library.Pages).
func LibraryCountsSQL(d Dialect, owner string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	fb := &sqlBuilder{d: d}
	filter := fb.filter(owner, f)
	// Arguments follow their marks, in the order the text is written.
	all := counts{total: "COUNT(*)", needsYou: sum(b.needsYou(owner, f.Now)), starred: sum(b.starred(owner)), matching: "0", matchingNeedsYou: "0"}
	// Unfiltered, every row matches: one pass counts both.
	all.everyMatches = filter == ""
	sql := all.pass(b.base(owner, f.Archived))
	if filter != "" {
		matches := counts{total: "0", needsYou: "0", starred: "0", matching: "COUNT(*)", matchingNeedsYou: sum(b.needsYou(owner, f.Now))}
		sql += "\nUNION ALL\n" + matches.pass(b.base(owner, f.Archived)+filter)
		b.args = append(b.args, fb.args...)
	}
	return b.finish(sql), b.args
}

// LibrarySessionCountsSQL is the query that counts the agents' unstarred
// artifacts of each session in ids: how many, how many the owner has not
// seen as they are now, and how many wait on the owner.
func LibrarySessionCountsSQL(d Dialect, owner string, ids []string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	// Arguments follow their marks, in the order the text is written.
	sql := `SELECT t.session_id, COUNT(*), ` + sum(factUnread) + `, ` + sum(b.needsYou(owner, f.Now)) + `
FROM threads t WHERE ` + b.base(owner, f.Archived) + ` AND ` + factAuthor + ` = '` + permissiondomain.AuthorAgent + `'
  AND t.session_id IN (` + b.list(ids) + `) AND NOT ` + b.starred(owner) + `
GROUP BY t.session_id`
	return b.finish(sql), b.args
}

type counts struct {
	total, needsYou, starred, matching, matchingNeedsYou string
	// everyMatches: there is no filter, so the matching counts are the
	// totals, read from them rather than worked out again.
	everyMatches bool
}

// pass groups the owner's rows where holds by machine, client and author, in
// the order of the index threads_owner_counts (no sort).
func (c counts) pass(where string) string {
	matching := "g.matching, g.matching_needs_you"
	if c.everyMatches {
		matching = "g.total, g.needs_you"
	}
	return `SELECT g.machine_id, COALESCE(m.name, ''), COALESCE(m.created_at, 0), g.client_name, g.author, g.total, g.needs_you,
  g.starred, ` + matching + `
FROM (SELECT t.machine_id, t.client_name, ` + factAuthor + ` AS author, ` + c.total + ` AS total, ` + c.needsYou + ` AS needs_you, ` +
		c.starred + ` AS starred, ` + c.matching + ` AS matching, ` + c.matchingNeedsYou + ` AS matching_needs_you
  FROM threads t WHERE ` + where + ` GROUP BY t.machine_id, t.client_name, ` + factAuthor + `) g
LEFT JOIN machines m ON m.id = g.machine_id`
}

func sum(cond string) string { return "SUM(" + boolean(cond) + ")" }
