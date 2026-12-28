package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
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
	// factAsked: a question on it is open.
	factAsked = `t.open_questions > 0`
	// factShared: a copy accepted from someone else, shown as Shared with you.
	factShared = `(t.author = '` + permissiondomain.AuthorShared + `')`
)

// OpenPageSQL is whether the row sc of sent_copies is a public page that
// anybody can open at now: not removed, switched off (Page.Shut), ended or
// taken down. One whose host never answered may be open, so it counts. The
// filter Public and the row's sign both ask it. taken_down is what another
// server said of its page; of a page here the reports say it.
func OpenPageSQL(now string) string {
	return `sc.audience = '` + sharingdomain.AudiencePublic + `' AND sc.removed_at IS NULL AND sc.off_at = 0 AND sc.taken_down = 0
  AND (sc.ends_at = 0 OR sc.ends_at > ` + now + `)
  AND NOT EXISTS (SELECT 1 FROM copies c WHERE c.id IN (sc.remote_id, sc.copy_id) AND c.slug IN (` + slugsDownSQL("/p/") + `))`
}

// slugsDownSQL is the slugs of the copies, or the ids of the share links,
// whose address, prefix and slug or id, an admin took down. It reads the reports once per query, not once per copy: no
// index finds them by path.
func slugsDownSQL(prefix string) string {
	return `SELECT substr(d.path, 4) FROM reports d WHERE d.status IN ('` + legal.ReportDisabled + `', '` + legal.ReportCountered + `', '` + legal.ReportUpheld +
		`') AND substr(d.path, 1, 3) = '` + prefix + `'`
}

// LibraryPageSQL is the query for one page of the library and its arguments.
// It selects the columns LibraryPage scans.
func LibraryPageSQL(d Dialect, owner string, q library.PageQuery) (string, []any) {
	b := &sqlBuilder{d: d}
	// The flag needs one key lookup per displayed row, not the set of all stars.
	const star = `COALESCE((SELECT 1 FROM stars st WHERE st.owner_id = t.owner_id AND st.artifact_id = t.id), 0)`
	// Keep mentions separate so the row can name the decision. The store
	// combines both flags for Needs you, as needsYou does for counts and filters.
	waiting := boolean(factAsked + " OR t.id IN (" + b.wantsReadIDs(owner, q.Filter.Now) + ")")
	mentions := boolean("t.id IN (" + b.mentionIDs(owner) + ")")
	cols := `SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at,
  t.read_at, COALESCE(m.name, ''), COALESCE(s.agent, ''), COALESCE(s.repo, ''), t.post_count, t.question_posts, t.open_questions,
  ` + factAuthor + `, t.kind, t.unpublished, t.summary, t.client_id, t.client_name, ` + star + `, ` + waiting + `, ` + mentions
	where := b.base(owner, q.Filter.Archived) + b.filter(owner, q.Filter)
	if q.After != nil {
		where += " AND (t.updated_at, " + b.byteOrder("t.id") + ") < (" + b.arg(q.After.UpdatedAt) + ", " + b.byteOrderArg(q.After.ID) + ")"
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
// and author, with and without the filter: one pass over the owner's rows, in
// machine order on an index that holds every column it reads, asking the
// filter once a row. The machines are joined to the groups, not the rows; the
// caller adds up the rows of the same group (library.FoldCounts). It runs as
// its own statement, not with LibraryPageSQL in one snapshot (see
// library.Pages).
func LibraryCountsSQL(d Dialect, owner string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	needsYou := func() string { return b.needsYou(owner, f.Now) }
	keptRow := func() string { return "CASE WHEN " + needsYou() + " THEN " + oneNeedsYou + " + 1 ELSE 1 END" }
	where := func() string { return b.base(owner, f.Archived) }
	// Arguments follow their marks, in the order the text is written.
	totals := "COUNT(*) AS total, " + count(needsYou()) + " AS needs_you, " + count(anyOf(func() string { return b.starredIDs(owner) })) + " AS starred"
	matching := "g.kept & (" + oneNeedsYou + " - 1), g.kept / " + oneNeedsYou
	var passes string
	switch {
	case (&sqlBuilder{d: d}).filter(owner, f) == "":
		matching = "g.total, g.needs_you" // every row matches
		passes = countPass(totals+", 0 AS kept", where())
	case f.MachineID != "" || f.SessionID != "":
		// An index finds these rows: reading them on their own costs less
		// than asking every row.
		passes = countPass(totals+", 0 AS kept", where()) + "\nUNION ALL\n" +
			countPass("0 AS total, 0 AS needs_you, 0 AS starred, "+addUp(keptRow()), where()+b.filter(owner, f))
	default:
		passes = countPass(totals+", "+addUp("CASE WHEN 1 = 1"+b.filter(owner, f)+" THEN "+keptRow()+" ELSE 0 END"), where())
	}
	return b.finish(`SELECT g.machine_id, COALESCE(m.name, ''), COALESCE(m.created_at, 0), g.client_name, g.author, g.total, g.needs_you,
  g.starred, ` + matching + `
FROM (` + passes + `) g
LEFT JOIN machines m ON m.id = g.machine_id`), b.args
}

// oneNeedsYou is one row that needs the owner in the column kept, which holds
// two counts so that a pass asks the filter once a row: the rows kept, and
// from this bit up those of them that need the owner.
const oneNeedsYou = "4294967296"

// countPass groups the owner's rows where holds by machine, client and author,
// in the order of the index threads_owner_counts (no sort).
func countPass(columns, where string) string {
	return `SELECT t.machine_id, t.client_name, ` + factAuthor + ` AS author, ` + columns + `
  FROM threads t WHERE ` + where + ` GROUP BY t.machine_id, t.client_name, ` + factAuthor
}

func addUp(kept string) string { return "CAST(SUM(" + kept + ") AS BIGINT) AS kept" }

// count is how many rows cond holds for; over many rows it costs less than sum.
func count(cond string) string { return "COUNT(CASE WHEN " + cond + " THEN 1 END)" }

func sum(cond string) string { return "SUM(" + boolean(cond) + ")" }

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
