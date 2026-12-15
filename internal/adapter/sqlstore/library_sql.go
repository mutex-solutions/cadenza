package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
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
// counts cannot disagree.
const (
	// factAuthor is who made the artifact. Every artifact is an agent's
	// until owner artifacts (ADR-0002) add threads.author.
	factAuthor = `'` + spec.AuthorAgent + `'`
	// factNeedsYou: an open question. Approvals, access requests and publish
	// requests join it as their tables arrive.
	factNeedsYou = `(t.open_questions > 0)`
	factApproved = `(t.status = '` + spec.ThreadApproved + `')`
	// factPublic: a copy on a share host. No copies exist before sharing.
	factPublic = `(1 = 0)`
	// factReadable: agents can read it beyond the level, through a grant or
	// a wider rule. Neither exists before the permission core.
	factReadable = `(1 = 0)`
	// factShared: shared with you by someone else. Nothing is before sharing.
	factShared = `(1 = 0)`
)

// LibraryPageSQL is the query for one page of the library and its arguments.
// It selects the columns LibraryPage scans.
func LibraryPageSQL(d Dialect, owner string, q library.PageQuery) (string, []any) {
	b := &sqlBuilder{d: d}
	// Arguments follow their marks: the selected star flag, then the conditions.
	cols := `SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at,
  t.read_at, COALESCE(m.name, ''), COALESCE(s.agent, ''), COALESCE(s.repo, ''), t.post_count, t.open_questions,
  ` + factAuthor + `, ` + boolean(b.starred(owner)) + `, ` + boolean(factNeedsYou)
	where := b.base(owner, q.Filter.Archived) + b.filter(owner, q.Filter)
	if q.After != nil {
		where += " AND (t.updated_at, t.id) < (" + b.arg(q.After.UpdatedAt) + ", " + b.arg(q.After.ID) + ")"
	}
	sql := cols + `
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE ` + where + `
ORDER BY t.updated_at DESC, t.id DESC
LIMIT ` + b.arg(q.Limit)
	return b.finish(sql), b.args
}

// LibraryCountsSQL is the query that counts the library per machine and
// author, with and without the filter. The whole library is one pass over
// the owner's rows (on an index that holds every column it reads); with a
// filter, the matching rows are a second pass that the engine starts from
// the filter's best index (the search, a machine), not from every row.
// Machines are joined to the groups, not to the rows.
func LibraryCountsSQL(d Dialect, owner string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	// Arguments follow their marks, in the order the text is written; the
	// filter's own go after the second pass's owner.
	head := `SELECT t.machine_id, ` + factAuthor + ` AS author, 1 AS total, ` + boolean(factNeedsYou) + ` AS needs_you, ` +
		boolean(b.starred(owner)) + ` AS starred, `
	fb := &sqlBuilder{d: d}
	filter := fb.filter(owner, f)
	var all string
	if filter == "" {
		// Unfiltered, every row matches: one pass counts both.
		all = head + `1 AS matching, ` + boolean(factNeedsYou) + ` AS matching_needs_you FROM threads t WHERE ` +
			b.base(owner, f.Archived)
	} else {
		all = head + `0 AS matching, 0 AS matching_needs_you FROM threads t WHERE ` + b.base(owner, f.Archived) + `
    UNION ALL
    SELECT t.machine_id, ` + factAuthor + `, 0, 0, 0, 1, ` + boolean(factNeedsYou) + ` FROM threads t WHERE ` +
			b.base(owner, f.Archived) + filter
		b.args = append(b.args, fb.args...)
	}
	sql := `SELECT g.machine_id, COALESCE(m.name, ''), COALESCE(m.created_at, 0), g.author, g.total, g.needs_you, g.starred,
  g.matching, g.matching_needs_you
FROM (
  SELECT x.machine_id, x.author, SUM(x.total) AS total, SUM(x.needs_you) AS needs_you, SUM(x.starred) AS starred,
    SUM(x.matching) AS matching, SUM(x.matching_needs_you) AS matching_needs_you
  FROM (` + all + `) x
  GROUP BY x.machine_id, x.author
) g
LEFT JOIN machines m ON m.id = g.machine_id`
	return b.finish(sql), b.args
}
