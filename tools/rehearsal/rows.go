package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// row is one database row, by column.
type row map[string]any

// table is every row of one table, by its primary key.
type table struct {
	key     []string // the columns of the primary key
	columns []string
	rows    map[string]row
}

// tables is a whole database.
type tables map[string]table

const versionsTable = "schema_migrations"

// read loads every row of the site's database, apart from what the
// rehearsal itself added and SQLite's search index, which is made from the rest.
func (s site) read(ctx context.Context) (tables, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	names, err := tableNames(ctx, db, s.engine())
	if err != nil {
		return nil, err
	}
	out := tables{}
	for _, name := range names {
		if out[name], err = readTable(ctx, db, s.engine(), name); err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if name == searchParts {
			out[name] = out[name].without("key")
		}
	}
	return out, nil
}

func tableNames(ctx context.Context, db *sql.DB, engine string) ([]string, error) {
	q := `SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename NOT LIKE 'rehearsal%' ORDER BY 1`
	if engine == engineSQLite {
		q = `SELECT name FROM sqlite_master t WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'rehearsal%'
AND sql NOT LIKE 'CREATE VIRTUAL%' AND NOT EXISTS (SELECT 1 FROM sqlite_master v WHERE v.sql LIKE 'CREATE VIRTUAL%' AND t.name LIKE v.name || '_%') ORDER BY 1`
	}
	return column(ctx, db, q)
}

func column(ctx context.Context, db *sql.DB, q string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func primaryKey(ctx context.Context, db *sql.DB, engine, name string) ([]string, error) {
	if engine == engineSQLite {
		return column(ctx, db, `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, name)
	}
	return column(ctx, db, `SELECT a.attname FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
WHERE i.indisprimary AND i.indrelid = ('public.' || quote_ident($1))::regclass ORDER BY array_position(i.indkey::int2[], a.attnum)`, name)
}

func readTable(ctx context.Context, db *sql.DB, engine, name string) (table, error) {
	t := table{rows: map[string]row{}}
	key, err := primaryKey(ctx, db, engine, name)
	if err != nil {
		return t, err
	}
	t.key = key
	rows, err := db.QueryContext(ctx, `SELECT * FROM "`+name+`"`) //nolint:gosec // the name comes from the database's own list
	if err != nil {
		return t, err
	}
	defer rows.Close()
	if t.columns, err = rows.Columns(); err != nil {
		return t, err
	}
	for rows.Next() {
		values, into := make([]any, len(t.columns)), make([]any, len(t.columns))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return t, err
		}
		r := row{}
		for i, c := range t.columns {
			r[c] = plain(values[i])
		}
		t.put(r.key(key), r)
	}
	return t, rows.Err()
}

// without is the table without a column that only numbers its rows, in the
// order they were written.
func (t table) without(number string) table {
	out := table{columns: slices.DeleteFunc(t.columns, func(c string) bool { return c == number }), rows: map[string]row{}}
	for _, r := range t.rows {
		delete(r, number)
		out.put(r.key(nil), r)
	}
	return out
}

// put adds a row. Equal rows of a table without a key are numbered, so one
// that is there twice is not taken for one.
func (t table) put(key string, r row) {
	name := key
	for n := 2; t.rows[name] != nil; n++ {
		name = fmt.Sprintf("%s #%d", key, n)
	}
	t.rows[name] = r
}

// plain makes values of both engines comparable: bytes that are no text show as hex.
func plain(v any) any {
	b, ok := v.([]byte)
	if !ok {
		return v
	}
	if utf8.Valid(b) {
		return string(b)
	}
	return hex.EncodeToString(b)
}

// key names a row by its primary key, or by all of it when the table has none.
func (r row) key(columns []string) string {
	if len(columns) == 0 {
		columns = slices.Sorted(maps.Keys(r))
	}
	parts := make([]string, len(columns))
	for i, c := range columns {
		parts[i] = fmt.Sprint(r[c])
	}
	return strings.Join(parts, "/")
}

// by is the table's rows named by other columns.
func (t table) by(key []string) map[string]row {
	out := make(map[string]row, len(t.rows))
	for _, r := range t.rows {
		out[r.key(key)] = r
	}
	return out
}

// compareRows finds every old row that is gone, every row that is new and
// every old column with another value. New columns and tables are no
// difference, nor is another primary key: rows are found by their old one.
func compareRows(before, after tables) differences {
	var out differences
	for name, old := range before {
		if name == versionsTable {
			continue
		}
		now, ok := after[name]
		if !ok {
			out.add(difference{where: name, kind: lost, was: fmt.Sprintf("a table of %d rows", len(old.rows))})
			continue
		}
		if len(old.key) > 0 && !slices.Equal(old.key, now.key) {
			now.rows = now.by(old.key)
		}
		for key, was := range old.rows {
			is, ok := now.rows[key]
			if !ok {
				out.add(difference{where: name, kind: lost, was: show(was), row: was})
				continue
			}
			for _, c := range old.columns {
				if v, ok := is[c]; !ok || !sameValue(was[c], v) {
					out.add(difference{where: name + "." + c, kind: changed, was: show(was[c]), is: show(is[c]), row: was})
				}
			}
		}
		for key, is := range now.rows {
			if _, ok := old.rows[key]; !ok {
				out.add(difference{where: name, kind: gained, is: show(is), now: is})
			}
		}
	}
	return out
}

func sameValue(a, b any) bool { return a == b || bytes.Equal([]byte(show(a)), []byte(show(b))) }

func show(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// versions are the schema versions a database has had applied.
func (t tables) versions() []int64 {
	var out []int64
	for _, r := range t[versionsTable].rows {
		if v, ok := r["version"].(int64); ok {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

// newVersions are the migrations an upgrade ran, oldest first: read from the
// databases, so the rehearsal needs no list of them.
func newVersions(before, after tables) []int64 {
	had := before.versions()
	return slices.DeleteFunc(after.versions(), func(v int64) bool { return slices.Contains(had, v) })
}
