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
// the owner's rows, in machine order on an index that holds every column it
// reads; with a filter, the matching rows are a second pass. Each pass is
// grouped on its own and the machines joined to the groups, not the rows;
// the caller adds up the rows of the same group (library.FoldCounts). It
// runs as its own statement, not with LibraryPageSQL in one snapshot (see
// library.Pages).
func LibraryCountsSQL(d Dialect, owner string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	fb := &sqlBuilder{d: d}
	filter := fb.filter(owner, f)
	// Arguments follow their marks, in the order the text is written.
	all := counts{total: "COUNT(*)", needsYou: sum(factNeedsYou), starred: sum(b.starred(owner)), matching: "0", matchingNeedsYou: "0"}
	if filter == "" {
		// Unfiltered, every row matches: one pass counts both.
		all.matching, all.matchingNeedsYou = "COUNT(*)", sum(factNeedsYou)
	}
	sql := all.pass(b.base(owner, f.Archived))
	if filter != "" {
		matches := counts{total: "0", needsYou: "0", starred: "0", matching: "COUNT(*)", matchingNeedsYou: sum(factNeedsYou)}
		sql += "\nUNION ALL\n" + matches.pass(b.base(owner, f.Archived)+filter)
		b.args = append(b.args, fb.args...)
	}
	return b.finish(sql), b.args
}

// counts are the SQL of the counts one pass makes.
type counts struct{ total, needsYou, starred, matching, matchingNeedsYou string }

// pass groups the owner's rows where holds by machine and author.
func (c counts) pass(where string) string {
	return `SELECT g.machine_id, COALESCE(m.name, ''), COALESCE(m.created_at, 0), g.author, g.total, g.needs_you, g.starred,
  g.matching, g.matching_needs_you
FROM (SELECT t.machine_id, ` + factAuthor + ` AS author, ` + c.total + ` AS total, ` + c.needsYou + ` AS needs_you, ` +
		c.starred + ` AS starred, ` + c.matching + ` AS matching, ` + c.matchingNeedsYou + ` AS matching_needs_you
  FROM threads t WHERE ` + where + ` GROUP BY t.machine_id) g
LEFT JOIN machines m ON m.id = g.machine_id`
}

func sum(cond string) string { return "SUM(" + boolean(cond) + ")" }
