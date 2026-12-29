package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// restRows is how many rows a table gets that nothing else filled, or as many as its rules allow.
	restRows = 200
	// mostForms is how many ways to fill in a row are tried in a table with CHECKs.
	mostForms = 2000
	// aDay is how far the times in made rows lie ahead, so no sweep takes them for old.
	aDay = 24 * time.Hour
)

// fillRest gives every table without a row some that the table's own rules
// accept: what a migration does to a table shows only on rows. They are made
// from the schema. Most belong to accounts that don't exist, so nobody sees them.
// It returns the tables that still have none, each with the reason.
func (s site) fillRest(ctx context.Context) (map[string]error, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if s.pg == nil {
		db.SetMaxOpenConns(1) // the setting is the connection's
		if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
			return nil, err
		}
	}
	names, err := tableNames(ctx, db, s.engine())
	if err != nil {
		return nil, err
	}
	shapes := make([]shape, len(names))
	for i, name := range names {
		if shapes[i], err = readShape(ctx, db, s.engine(), name); err != nil {
			return nil, fmt.Errorf("the rules of %s: %w", name, err)
		}
	}
	why := map[string]error{}
	for _, sh := range parentsFirst(shapes) {
		n, err := countRows(ctx, db, sh.name)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			why[sh.name] = fillTable(ctx, db, s.engine(), sh, restRows)
		}
	}
	none := map[string]error{}
	for _, name := range names { // at the end: a trigger may fill a table or empty it
		n, err := countRows(ctx, db, name)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			none[name] = why[name]
		}
	}
	return none, nil
}

func countRows(ctx context.Context, db *sql.DB, name string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM "`+name+`"`).Scan(&n)
	return n, err
}

// form is one way to fill in a row: which of its choices each column takes.
type form []int

// fillTable makes up to count rows. Rows take turns in the forms the table
// accepts, so that a column that may be NULL is both. A row nothing fits, such
// as the second one of a table that may have one, is left out.
func fillTable(ctx context.Context, db *sql.DB, engine string, s shape, count int) error {
	linked, err := parentRows(ctx, db, engine, s)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var forms []form
	var refused error
	for _, f := range s.forms() {
		switch err := s.insert(ctx, tx, linked, f, 1, false); {
		case err == nil:
			forms = append(forms, f)
		case ctx.Err() != nil:
			return err
		case refused == nil:
			refused = err
		}
	}
	if len(forms) == 0 {
		return fmt.Errorf("it accepts no made row: %w", refused)
	}
	for i := range count {
		_ = s.insert(ctx, tx, linked, forms[i%len(forms)], i+1, true)
	}
	return errors.Join(ctx.Err(), tx.Commit())
}

// forms are the ways to fill in a row. Columns a CHECK names are tried in every
// combination; the others that may be NULL are all set or all NULL.
func (s shape) forms() []form {
	first, second := make(form, len(s.columns)), make(form, len(s.columns))
	var several []int
	for c, f := range s.columns {
		if n := len(s.choices(f, 1)); n > 2 || n == 2 && !f.null {
			several = append(several, c)
		} else {
			second[c] = n - 1
		}
	}
	out := []form{first}
	if !slices.Equal(first, second) {
		out = append(out, second)
	}
	for _, c := range several {
		had := out
		for n := 1; n < len(s.choices(s.columns[c], 1)); n++ {
			for _, f := range had {
				if len(out) >= mostForms {
					return out
				}
				more := slices.Clone(f)
				more[c] = n
				out = append(out, more)
			}
		}
	}
	return out
}

// insert puts row i in, or only tries it.
func (s shape) insert(ctx context.Context, tx *sql.Tx, linked []map[string]string, f form, i int, keep bool) error {
	var into, values []string
	for c, col := range s.columns {
		choices := s.choices(col, i)
		into, values = append(into, `"`+col.name+`"`), append(values, choices[f[c]%len(choices)])
	}
	if len(linked) > 0 {
		for own, v := range linked[(i-1)%len(linked)] {
			if c := slices.Index(into, `"`+own+`"`); c >= 0 {
				values[c] = v
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT made`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`, s.name, strings.Join(into, ", "), strings.Join(values, ", ")))
	if err != nil || !keep {
		_, undo := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT made`)
		err = errors.Join(err, undo)
	}
	_, done := tx.ExecContext(ctx, `RELEASE SAVEPOINT made`)
	return errors.Join(err, done)
}

// parentRows are the values the columns of foreign keys take in each row, as SQL:
// those of rows that are there. A parent without a row leaves them NULL, which the table may refuse.
func parentRows(ctx context.Context, db *sql.DB, engine string, s shape) ([]map[string]string, error) {
	quote := "quote"
	if engine == enginePostgres {
		quote = "quote_nullable"
	}
	out := make([]map[string]string, restRows)
	for i := range out {
		out[i] = map[string]string{}
	}
	for _, p := range s.parents {
		for k, from := range p.from {
			values, err := column(ctx, db, fmt.Sprintf(`SELECT %s("%s") FROM "%s" ORDER BY "%s" LIMIT %d`, quote, from, p.table, strings.Join(p.from, `", "`), restRows))
			if err != nil {
				return nil, err
			}
			for i := range out {
				out[i][p.own[k]] = "NULL"
				if len(values) > 0 {
					out[i][p.own[k]] = values[i%len(values)]
				}
			}
		}
	}
	return out, nil
}

// madeValue is a column's value in row i, as SQL.
func madeValue(name, kind string, i int) string {
	switch {
	case strings.Contains(kind, "bool"):
		return []string{"TRUE", "FALSE"}[i%2]
	case strings.Contains(kind, "int") && (strings.HasSuffix(name, "_at") || strings.HasSuffix(name, "_until")):
		return fmt.Sprint(time.Now().Add(aDay).UnixMilli() + int64(i))
	case strings.Contains(kind, "int"):
		return fmt.Sprint(i)
	case strings.Contains(kind, "bytea"):
		return fmt.Sprintf(`'\x%04x'`, i)
	case strings.Contains(kind, "blob"):
		return fmt.Sprintf("x'%04x'", i)
	case strings.Contains(kind, "double"), strings.Contains(kind, "real"):
		return fmt.Sprintf("%d.5", i)
	default:
		return fmt.Sprintf("'made %s %d'", name, i)
	}
}
