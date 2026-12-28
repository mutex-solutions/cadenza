package sqlstore

import (
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func boolean(cond string) string { return "CASE WHEN " + cond + " THEN 1 ELSE 0 END" }

// byteOrder orders a text column by its bytes on both engines: SQLite's
// default collation is binary, and Postgres's locale collation could order
// ties differently from Go's byte comparison.
func (b *sqlBuilder) byteOrder(col string) string {
	if b.d == Postgres {
		return col + ` COLLATE "C"`
	}
	return col
}

// byteOrderArg is a text parameter ordered by bytes on both engines.
func (b *sqlBuilder) byteOrderArg(v string) string {
	if b.d == Postgres {
		return "CAST(" + b.arg(v) + ` AS TEXT) COLLATE "C"`
	}
	return b.arg(v)
}

// sqlBuilder collects arguments while a query is written with ? marks.
type sqlBuilder struct {
	d    Dialect
	args []any
	// said is the number of each value written with same.
	said map[any]int
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "?"
}

// same is the mark of a value the query names in many places, such as the
// owner: it is bound once and later named by its number (?3), which both
// engines read. So a long query stays under the engine's limit of arguments.
func (b *sqlBuilder) same(v any) string {
	if n, ok := b.said[v]; ok {
		return "?" + strconv.Itoa(n)
	}
	if b.said == nil {
		b.said = map[any]int{}
	}
	b.said[v] = len(b.args) + 1
	return b.arg(v)
}

// finish numbers the marks for Postgres ($1, $2, …). A mark that has its
// number already (see same) keeps it. A ? inside a quoted
// string or name ('…' or "…", with doubled quotes inside) is text, not a
// mark, and is left as it is. Values always go in through arg, so the
// only ? in such quotes is one written into the query by hand.
func (b *sqlBuilder) finish(sql string) string {
	if b.d != Postgres {
		return sql
	}
	var out strings.Builder
	n := 0
	var quote byte // the quote we are inside, or 0
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case quote != 0:
			// A doubled quote closes and reopens: the state is right either way.
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
			out.WriteByte('$')
			if i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
				continue // a mark with its number, written by same
			}
			n++
			out.WriteString(strconv.Itoa(n))
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

func (b *sqlBuilder) base(owner string, archived bool) string {
	w := "t.owner_id = " + b.same(owner)
	if !archived {
		w += " AND t.status <> '" + librarydomain.ThreadArchived + "'"
	}
	return w
}

// filter is the filter and search as " AND …" conditions, or "".
func (b *sqlBuilder) filter(owner string, f library.Filter) string {
	var w strings.Builder
	and := func(cond string) { w.WriteString(" AND " + cond) }
	if len(f.Words) > 0 {
		and(b.search(owner, f.Words, f.Places))
	}
	if f.NeedsYou {
		and(b.needsYou(owner, f.Now))
	}
	if f.Starred {
		and(b.starred(owner))
	}
	switch f.Who {
	case librarydomain.WhoYours:
		and(factAuthor + " = '" + permissiondomain.AuthorOwner + "'")
	case librarydomain.WhoAgents:
		and("(" + factAuthor + " = '" + permissiondomain.AuthorAgent + "' AND NOT " + factShared + ")")
	case librarydomain.WhoShared:
		and(factShared)
	}
	if f.MachineID != "" {
		and("t.machine_id = " + b.arg(f.MachineID))
	}
	if f.SessionID != "" {
		and("t.session_id = " + b.arg(f.SessionID))
	}
	if f.Agent != "" {
		and(b.madeBy(owner, f.Agent))
	}
	for _, a := range f.Also {
		if cond := b.also(owner, a, f.Now); cond != "" {
			and(cond)
		}
	}
	return w.String()
}

// also is one of the filter's switches as a condition, or "" for a name it doesn't know.
func (b *sqlBuilder) also(owner, name string, now int64) string {
	switch name {
	case librarydomain.AlsoOnlyYou:
		return b.onlyYou(owner, now)
	case librarydomain.AlsoPublic:
		return b.public(now)
	case librarydomain.AlsoReadable:
		return b.readable(owner)
	case librarydomain.AlsoApproved:
		return factApproved
	case librarydomain.AlsoArchived:
		return "t.status = '" + librarydomain.ThreadArchived + "'"
	}
	return ""
}

// search is every word matching: the start of a word of the title, the
// block names or the content (the full-text indexes), or part of the name of the machine,
// the agent or the repo (matched in Go beforehand: places[i] is word i's).
// Every subquery is independent of the row, so the engine builds each set
// once per query and a row costs a lookup per set. The words that match no
// name share one set on SQLite.
func (b *sqlBuilder) search(owner string, words []string, places []librarydomain.PlaceMatch) string {
	var conds, textOnly []string
	for i, w := range words {
		if i < len(places) && !places[i].Empty() {
			conds = append(conds, "("+b.textMatch(owner, w)+b.placeMatch(owner, places[i])+")")
			continue
		}
		textOnly = append(textOnly, w)
	}
	if len(textOnly) > 0 {
		conds = append(conds, b.textMatch(owner, textOnly...))
	}
	return strings.Join(conds, " AND ")
}

// placeMatch is " OR …" for the machines, agents and repos a word matched.
func (b *sqlBuilder) placeMatch(owner string, p librarydomain.PlaceMatch) string {
	var w string
	if len(p.MachineIDs) > 0 {
		w += " OR t.machine_id IN (" + b.list(p.MachineIDs) + ")"
	}
	if len(p.Agents)+len(p.Repos) == 0 {
		return w
	}
	// Marks in text order: the owner, then the agents, then the repos.
	w += " OR t.session_id IN (SELECT ss.id FROM agent_sessions ss WHERE ss.owner_id = " + b.same(owner) + " AND ("
	var by []string
	if len(p.Agents) > 0 {
		by = append(by, "ss.agent IN ("+b.list(p.Agents)+")")
	}
	if len(p.Repos) > 0 {
		by = append(by, "ss.repo IN ("+b.list(p.Repos)+")")
	}
	return w + strings.Join(by, " OR ") + "))"
}

func (b *sqlBuilder) list(values []string) string {
	marks := make([]string, len(values))
	for i, v := range values {
		marks[i] = b.arg(v)
	}
	return strings.Join(marks, ", ")
}

// textMatch is, for each of words, the title, the block names or one place of
// the content having it (searchtext.Has), through each engine's full-text
// indexes: one word may be in the title and the next in the content. The
// service only passes words SearchWords made, but the store does not rely on
// it: Pieces holds no ASCII but letters and digits, and none for a word without
// any, which matches nothing. So no quote, operator or column name in a word
// ever reaches the engine's search syntax.
func (b *sqlBuilder) textMatch(owner string, words ...string) string {
	var conds, whole []string
	for _, w := range words {
		pieces := searchtext.Pieces(w)
		switch {
		case len(pieces) == 0:
			return "1 = 0"
		case b.d == Postgres:
			conds = append(conds, b.eitherIndex(owner, pieces))
		case len(pieces) == 1:
			whole = append(whole, pieces[0])
		default:
			conds = append(conds, b.docWithAll(owner, pieces))
		}
	}
	if len(whole) > 0 {
		// SQLite's index has one row per artifact, numbered with
		// threads.search_key: one lookup answers all these words.
		pieces := make([][]string, len(whole))
		for i, w := range whole {
			pieces[i] = []string{w}
		}
		conds = append(conds, "t.search_key IN (SELECT rowid FROM threads_search WHERE threads_search MATCH "+b.arg(allStart(b.d, whole))+
			b.notWaiting(owner)+b.orWaiting(owner, pieces...)+")")
	}
	return "(" + strings.Join(conds, " AND ") + ")"
}

// docWithAll is, on SQLite, the artifact having all pieces of one word in one
// place. The index only says that the artifact has them: the words of those it
// gives are read, about 40 µs for a long text. So a row that is out of date
// finds nothing old here.
func (b *sqlBuilder) docWithAll(owner string, pieces []string) string {
	return "t.search_key IN (SELECT x.search_key FROM threads_search CROSS JOIN search_keys k ON k.key = threads_search.rowid CROSS JOIN threads x ON x.id = k.thread_id" +
		" WHERE threads_search MATCH " + b.arg(allStart(b.d, pieces)) + " AND x.owner_id = " + b.same(owner) + " AND " + b.wordsHave(pieces) +
		b.orWaiting(owner, pieces) + ")"
}

// notWaiting leaves out the rows of SQLite's index that are out of date
// (searchwaiting.go).
func (b *sqlBuilder) notWaiting(owner string) string {
	return " AND threads_search.rowid NOT IN (" + WaitingKeys + " AND x.owner_id = " + b.same(owner) + ")"
}

// orWaiting adds the artifacts of those rows whose own words have every one
// of the query words, given as their pieces.
func (b *sqlBuilder) orWaiting(owner string, words ...[]string) string {
	q := " UNION ALL " + WaitingKeys + " AND x.owner_id = " + b.same(owner)
	for _, pieces := range words {
		q += " AND " + b.wordsHave(pieces)
	}
	return q
}

// wordsHave is, on SQLite, one place of the artifact x having all pieces of a
// word: its title, its block names or a place of its content.
func (b *sqlBuilder) wordsHave(pieces []string) string {
	return "(" + b.inOneName(pieces) +
		" OR EXISTS (SELECT 1 FROM search_parts p WHERE p.owner_id = x.owner_id AND p.thread_id = x.id AND " + b.partMatch(pieces) + "))"
}

// eitherIndex is, on PostgreSQL, the title or a place of the content having
// for each piece a word that starts with it. The index of titles holds them
// together with the block names: with several pieces their words tell whether
// one of the two has all. The index of the content has a row per place.
func (b *sqlBuilder) eitherIndex(owner string, pieces []string) string {
	title := "t.id IN (SELECT x.id FROM threads x WHERE x.owner_id = " + b.same(owner) + " AND " + SearchVector +
		" @@ CAST(" + b.arg(allStart(b.d, pieces)) + " AS tsquery)"
	if len(pieces) > 1 {
		title += " AND (" + b.inOneName(pieces) + ")"
	}
	return "(" + title + ") OR t.id IN (SELECT p.thread_id FROM search_parts p WHERE p.owner_id = " + b.same(owner) + " AND " + b.partMatch(pieces) + "))"
}

// inOneName is the title or the block names of x having all pieces.
func (b *sqlBuilder) inOneName(pieces []string) string {
	return b.startIn("x.title_words", pieces) + " OR " + b.startIn("x.block_words", pieces)
}

// allStart asks, in the engine's search syntax, for a word starting with each
// piece. A piece cannot end the quotes around it (see textMatch).
func allStart(d Dialect, pieces []string) string {
	quote, start, and := `"`, `"*`, " AND "
	if d == Postgres {
		quote, start, and = "'", "':*", " & "
	}
	or := " OR "
	if d == Postgres {
		or = " | "
	}
	terms := make([]string, len(pieces))
	for i, p := range pieces {
		terms[i] = quote + p + start
		if other := searchtext.OtherTonePosition(p); other != "" {
			terms[i] = "(" + terms[i] + or + quote + other + start + ")"
		}
	}
	return strings.Join(terms, and)
}

// SearchVector is the Postgres search document. It must stay exactly the
// expression of the threads_search index (schema/postgres/0033_search_words.sql).
const SearchVector = `array_to_tsvector(string_to_array(x.title_words, ' ') || string_to_array(x.block_words, ' '))`
