package main

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// shape is what a table asks of its rows, read from the database itself, so a
// table of a later release needs no change here.
type shape struct {
	name    string
	columns []field
	parents []parent
	checks  []string // the text of each CHECK
}

// field is a column a row has to say something about: not one the database counts or computes itself.
type field struct {
	name, kind string
	null       bool
}

// parent is a foreign key: the columns, and those of the table they name.
type parent struct {
	table     string
	from, own []string // from the parent, and this table's own
}

// The columns of a table, in order: name, type and if it may be NULL.
const (
	fieldsSQLite = `SELECT name, lower(type), "notnull" = 0 AND pk = 0 FROM pragma_table_xinfo($1) WHERE hidden = 0 ORDER BY cid`
	// PostgreSQL's own counters go on from the last number they gave, so a
	// made number would be in the way of the server's next row.
	fieldsPostgres = `SELECT column_name, lower(data_type), is_nullable = 'YES' FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = $1 AND is_identity = 'NO' AND is_generated = 'NEVER' AND coalesce(column_default, '') NOT LIKE 'nextval(%'
ORDER BY ordinal_position`
)

// The foreign keys of a table, a row for each column: number, parent, the parent's column, its own column.
const (
	parentsSQLite = `SELECT f.id, f."table", coalesce(f."to", (SELECT name FROM pragma_table_info(f."table") WHERE pk = f.seq + 1)), f."from"
FROM pragma_foreign_key_list($1) f ORDER BY f.id, f.seq`
	parentsPostgres = `SELECT c.oid::bigint, p.relname, pa.attname, oa.attname FROM pg_constraint c JOIN pg_class p ON p.oid = c.confrelid
CROSS JOIN LATERAL unnest(c.confkey, c.conkey) WITH ORDINALITY AS k (theirs, own, n)
JOIN pg_attribute pa ON pa.attrelid = c.confrelid AND pa.attnum = k.theirs JOIN pg_attribute oa ON oa.attrelid = c.conrelid AND oa.attnum = k.own
WHERE c.contype = 'f' AND c.conrelid = ('public.' || quote_ident($1))::regclass ORDER BY c.oid, k.n`
)

func readShape(ctx context.Context, db *sql.DB, engine, name string) (shape, error) {
	s := shape{name: name}
	fields, parents := fieldsSQLite, parentsSQLite
	checks := `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = $1`
	if engine == enginePostgres {
		fields, parents = fieldsPostgres, parentsPostgres
		checks = `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE contype = 'c' AND conrelid = ('public.' || quote_ident($1))::regclass ORDER BY conname`
	}
	err := eachRow(ctx, db, fields, name, func(rows *sql.Rows) error {
		var f field
		err := rows.Scan(&f.name, &f.kind, &f.null)
		s.columns = append(s.columns, f)
		return err
	})
	if err != nil {
		return s, err
	}
	last := int64(-1)
	err = eachRow(ctx, db, parents, name, func(rows *sql.Rows) error {
		var id int64
		var table, from, own string
		if err := rows.Scan(&id, &table, &from, &own); err != nil {
			return err
		}
		if id != last {
			s.parents = append(s.parents, parent{table: table})
			last = id
		}
		p := &s.parents[len(s.parents)-1]
		p.from, p.own = append(p.from, from), append(p.own, own)
		return nil
	})
	if err != nil {
		return s, err
	}
	texts, err := column(ctx, db, checks, name)
	for _, t := range texts {
		s.checks = append(s.checks, checksIn(t)...)
	}
	return s, err
}

func eachRow(ctx context.Context, db *sql.DB, q, name string, do func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, q, name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := do(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

var (
	sqlComment = regexp.MustCompile(`--[^\n]*|(?s:/\*.*?\*/)`)
	checkStart = regexp.MustCompile(`(?i)\bCHECK\s*\(`)
	// written is a value in a CHECK: a text in quotes or a whole number.
	written = regexp.MustCompile(`'(?:[^']|'')*'|\b\d+\b`)
)

// checksIn cuts the conditions of every CHECK out of SQL.
func checksIn(sql string) []string {
	sql = sqlComment.ReplaceAllString(sql, "")
	var out []string
	for _, at := range checkStart.FindAllStringIndex(sql, -1) {
		depth, quoted := 1, false
		for i, c := range sql[at[1]:] {
			switch {
			case c == '\'':
				quoted = !quoted
			case quoted:
			case c == '(':
				depth++
			case c == ')':
				depth--
			}
			if depth == 0 {
				out = append(out, sql[at[1]:at[1]+i])
				break
			}
		}
	}
	return out
}

// choices are the values a column may try in row i, as SQL: the made one, NULL
// where it may be, and for a column a CHECK names what the CHECK compares with.
// There are as many in every row, in the same order.
func (s shape) choices(f field, i int) []string {
	if f.name == "used_at" && f.null { // what was used is swept away at the next start
		return []string{"NULL"}
	}
	out := []string{madeValue(f.name, f.kind, i)}
	if f.null {
		out = append(out, "NULL")
	}
	if len(s.checks) == 0 {
		return out
	}
	names := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(f.name) + `\b`)
	for _, check := range s.checks {
		if !names.MatchString(written.ReplaceAllString(check, "")) {
			continue
		}
		for _, v := range written.FindAllString(check, -1) {
			n, err := strconv.ParseInt(v, 10, 64)
			switch isInt := strings.Contains(f.kind, "int"); {
			case err == nil && isInt: // the number itself and those beside it, for < and >
				out = append(out, v, fmt.Sprint(n+1), fmt.Sprint(n-1))
			case err != nil && !isInt:
				out = append(out, v)
			}
		}
	}
	return out
}

// parentsFirst sorts tables so that each comes after those its foreign keys
// name. Tables that name each other stay as they are.
func parentsFirst(shapes []shape) []shape {
	byName := map[string]shape{}
	for _, s := range shapes {
		byName[s.name] = s
	}
	var out []shape
	seen := map[string]bool{}
	var visit func(shape)
	visit = func(s shape) {
		if seen[s.name] {
			return
		}
		seen[s.name] = true
		for _, p := range s.parents {
			if of, ok := byName[p.table]; ok {
				visit(of)
			}
		}
		out = append(out, s)
	}
	slices.SortFunc(shapes, func(a, b shape) int { return cmp.Compare(a.name, b.name) })
	for _, s := range shapes {
		visit(s)
	}
	return out
}
