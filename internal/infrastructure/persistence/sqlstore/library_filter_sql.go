package sqlstore

import (
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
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
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "?"
}

// finish numbers the marks for Postgres ($1, $2, …). A ? inside a quoted
// string or name ('…' or "…", with doubled quotes inside) is text, not a
// mark, and is left as it is. Values always go in through arg, so the
// only ? in such quotes is one written into the query by hand.
func (b *sqlBuilder) finish(sql string) string {
	if b.d != Postgres {
		return sql
	}
	var out strings.Builder
	n := 0
	var quote rune // the quote we are inside, or 0
	for _, c := range sql {
		switch {
		case quote != 0:
			// A doubled quote closes and reopens: the state is right either way.
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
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
	for _, a := range f.Also {
		switch a {
		case librarydomain.AlsoPublic:
			and(factPublic)
		case librarydomain.AlsoReadable:
			and(b.readable(owner))
		case librarydomain.AlsoApproved:
			and(factApproved)
		case librarydomain.AlsoArchived:
			and("t.status = '" + librarydomain.ThreadArchived + "'")
		}
	}
	return w.String()
}

// search is every word matching: the start of a word of the title or the
// block names (the full-text index), or part of the name of the machine,
// the agent or the repo (matched in Go beforehand: places[i] is word i's).
// Every subquery is independent of the row, so the engine builds each set
// once per query and a row costs a lookup per set.
func (b *sqlBuilder) search(owner string, words []string, places []librarydomain.PlaceMatch) string {
	conds := make([]string, len(words))
	for i, w := range words {
		c := b.textMatch(owner, w)
		if i < len(places) {
			c += b.placeMatch(owner, places[i])
		}
		conds[i] = "(" + c + ")"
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
	w += " OR t.session_id IN (SELECT ss.id FROM agent_sessions ss WHERE ss.owner_id = " + b.arg(owner) + " AND ("
	var by []string
	if len(p.Agents) > 0 {
		by = append(by, "ss.agent IN ("+b.list(p.Agents)+")")
	}
	if len(p.Repos) > 0 {
		by = append(by, "ss.repo IN ("+b.list(p.Repos)+")")
	}
	return w + strings.Join(by, " OR ") + "))"
}

// list is one mark per value, comma-separated.
func (b *sqlBuilder) list(values []string) string {
	marks := make([]string, len(values))
	for i, v := range values {
		marks[i] = b.arg(v)
	}
	return strings.Join(marks, ", ")
}

// textMatch is a title or block-name word starting with word, through each
// engine's full-text index. The service only passes words of letters and
// digits, but the store does not rely on it: word is split the same way,
// every part must match, and a word with no letter or digit matches
// nothing. So no quote, operator or column name in word ever reaches the
// engine's search syntax.
func (b *sqlBuilder) textMatch(owner, word string) string {
	parts := library.SearchWords(word)
	if len(parts) == 0 {
		return "1 = 0"
	}
	conds := make([]string, len(parts))
	for i, p := range parts {
		conds[i] = b.indexMatch(owner, p)
	}
	return "(" + strings.Join(conds, " AND ") + ")"
}

// indexMatch is a title or block-name word starting with part, which holds
// only letters and digits, so it cannot end the quotes around it.
func (b *sqlBuilder) indexMatch(owner, part string) string {
	if b.d == Postgres {
		return "t.id IN (SELECT x.id FROM threads x WHERE x.owner_id = " + b.arg(owner) + " AND " + SearchVector +
			" @@ to_tsquery('simple'::regconfig, " + b.arg("'"+part+"':*") + "))"
	}
	// SQLite numbers each thread's index row with threads.search_key.
	return "t.search_key IN (SELECT rowid FROM threads_search WHERE threads_search MATCH " + b.arg(`"`+part+`"*`) + ")"
}

// SearchVector is the Postgres search document. It must stay exactly the
// expression of the threads_search index (schema/postgres/0005_library.sql).
const SearchVector = `to_tsvector('simple'::regconfig, regexp_replace(x.title || ' ' || x.block_names, '[^[:alnum:]]+', ' ', 'g'))`
