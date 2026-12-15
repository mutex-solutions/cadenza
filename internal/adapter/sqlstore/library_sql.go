package sqlstore

import (
	"strconv"
	"strings"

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

// The library page's facts about one artifact, as SQL over the row t, its
// star st and its session s. Each is the one place its rule is written, so
// the filter, the row flags and the counts cannot disagree.
const (
	// factAuthor is who made the artifact. Every artifact is an agent's
	// until owner artifacts (ADR-0002) add threads.author.
	factAuthor = `'` + spec.AuthorAgent + `'`
	// factNeedsYou: an open question. Approvals, access requests and publish
	// requests join it as their tables arrive.
	factNeedsYou = `(t.open_questions > 0)`
	factStarred  = `(st.artifact_id IS NOT NULL)`
	factApproved = `(t.status = '` + spec.ThreadApproved + `')`
	// factPublic: a copy on a share host. No copies exist before sharing.
	factPublic = `(1 = 0)`
	// factReadable: agents can read it beyond the level, through a grant or
	// a wider rule. Neither exists before the permission core.
	factReadable = `(1 = 0)`
	// factShared: shared with you by someone else. Nothing is before sharing.
	factShared = `(1 = 0)`
)

const libraryFrom = `
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
LEFT JOIN stars st ON st.owner_id = t.owner_id AND st.artifact_id = t.id`

// LibraryPageSQL is the query for one page of the library and its arguments.
// It selects the columns LibraryPage scans.
func LibraryPageSQL(d Dialect, owner string, q library.PageQuery) (string, []any) {
	b := &sqlBuilder{d: d}
	where := b.base(owner, q.Filter.Archived) + b.filter(owner, q.Filter)
	if q.After != nil {
		where += " AND (t.updated_at, t.id) < (" + b.arg(q.After.UpdatedAt) + ", " + b.arg(q.After.ID) + ")"
	}
	sql := `SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at,
  t.read_at, COALESCE(m.name, ''), COALESCE(s.agent, ''), COALESCE(s.repo, ''), t.post_count, t.open_questions,
  ` + factAuthor + `, ` + boolean(factStarred) + `, ` + boolean(factNeedsYou) + libraryFrom + `
WHERE ` + where + `
ORDER BY t.updated_at DESC, t.id DESC
LIMIT ` + b.arg(q.Limit)
	return b.finish(sql), b.args
}

// LibraryCountsSQL is the query that counts the library per machine and
// author, with and without the filter, in one pass over the owner's rows.
// The filter is written once, as a 0/1 column, so its arguments are bound once.
func LibraryCountsSQL(d Dialect, owner string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	// Arguments follow their marks: the filter's first, then the owner.
	match := boolean("(1 = 1)" + b.filter(owner, f))
	sql := `SELECT x.machine_id, COALESCE(MAX(x.machine_name), ''), COALESCE(MAX(x.paired_at), 0), x.author,
  COUNT(*), SUM(x.needs_you), SUM(x.starred), SUM(x.matching), SUM(x.matching * x.needs_you)
FROM (SELECT t.machine_id, m.name AS machine_name, m.created_at AS paired_at, ` + factAuthor + ` AS author,
  ` + boolean(factNeedsYou) + ` AS needs_you, ` + boolean(factStarred) + ` AS starred, ` + match + ` AS matching` + libraryFrom + `
  WHERE ` + b.base(owner, f.Archived) + `) x
GROUP BY x.machine_id, x.author`
	return b.finish(sql), b.args
}

func boolean(cond string) string { return "CASE WHEN " + cond + " THEN 1 ELSE 0 END" }

// sqlBuilder collects arguments while a query is written with ? marks.
type sqlBuilder struct {
	d    Dialect
	args []any
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "?"
}

// finish numbers the marks for Postgres ($1, $2, …). The queries hold no
// other question marks.
func (b *sqlBuilder) finish(sql string) string {
	if b.d != Postgres {
		return sql
	}
	var out strings.Builder
	n := 0
	for _, c := range sql {
		if c == '?' {
			n++
			out.WriteString("$" + strconv.Itoa(n))
			continue
		}
		out.WriteRune(c)
	}
	return out.String()
}

func (b *sqlBuilder) base(owner string, archived bool) string {
	w := "t.owner_id = " + b.arg(owner)
	if !archived {
		w += " AND t.status <> '" + spec.ThreadArchived + "'"
	}
	return w
}

// filter is the filter and search as " AND …" conditions, or "".
func (b *sqlBuilder) filter(owner string, f library.Filter) string {
	var w strings.Builder
	and := func(cond string) { w.WriteString(" AND " + cond) }
	if f.NeedsYou {
		and(factNeedsYou)
	}
	if f.Starred {
		and(factStarred)
	}
	switch f.Who {
	case spec.WhoYours:
		and(factAuthor + " = '" + spec.AuthorOwner + "'")
	case spec.WhoAgents:
		and("(" + factAuthor + " = '" + spec.AuthorAgent + "' AND NOT " + factShared + ")")
	case spec.WhoShared:
		and(factShared)
	}
	if f.MachineID != "" {
		and("t.machine_id = " + b.arg(f.MachineID))
	}
	if f.SessionID != "" {
		and("t.session_id = " + b.arg(f.SessionID))
	}
	for _, a := range f.Also {
		and(map[string]string{spec.AlsoPublic: factPublic, spec.AlsoReadable: factReadable, spec.AlsoApproved: factApproved}[a])
	}
	for _, word := range f.Words {
		and(b.word(owner, word))
	}
	return w.String()
}

// word is one search word: a title or block-name word starting with it, or
// part of the machine's name, the agent or the repo. Every subquery is
// independent of the row, so each engine runs it once per query.
func (b *sqlBuilder) word(owner, word string) string {
	like := "%" + word + "%" // words hold letters and digits only: nothing to escape
	text := b.textMatch(word)
	return "(" + text +
		" OR t.machine_id IN (SELECT mm.id FROM machines mm WHERE mm.owner_id = " + b.arg(owner) + " AND lower(mm.name) LIKE " + b.arg(like) + ")" +
		" OR t.session_id IN (SELECT ss.id FROM agent_sessions ss WHERE ss.owner_id = " + b.arg(owner) +
		" AND (lower(ss.agent) LIKE " + b.arg(like) + " OR lower(ss.repo) LIKE " + b.arg(like) + ")))"
}

// SearchVector is the Postgres search document. It must stay exactly the
// expression of the threads_search index (schema/postgres/0004_library.sql).
const SearchVector = `to_tsvector('simple'::regconfig, regexp_replace(x.title || ' ' || x.block_names, '[^[:alnum:]]+', ' ', 'g'))`

// textMatch is a title or block-name word starting with word, through each
// engine's full-text index.
func (b *sqlBuilder) textMatch(word string) string {
	if b.d == Postgres {
		return "t.id IN (SELECT x.id FROM threads x WHERE " + SearchVector +
			" @@ to_tsquery('simple'::regconfig, " + b.arg("'"+word+"':*") + "))"
	}
	return `t.rowid IN (SELECT rowid FROM threads_search WHERE threads_search MATCH ` + b.arg(`"`+word+`"*`) + ")"
}
