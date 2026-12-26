package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// restRows is how many rows a table gets that nothing else filled.
const restRows = 200

// aDay is how far the times in made rows lie ahead, so no sweep takes them for old.
const aDay = 24 * time.Hour

// fillRest gives every table without a row some, made from the types of its
// columns: what a migration does to a table shows only on rows. They belong
// to accounts that don't exist, so nobody sees them.
func (s site) fillRest(ctx context.Context) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()
	names, err := tableNames(ctx, db, s.engine())
	if err != nil {
		return err
	}
	for _, name := range names {
		t, err := readTable(ctx, db, s.engine(), name)
		if err != nil {
			return err
		}
		if len(t.rows) > 0 {
			continue
		}
		err = fillTable(ctx, db, s.engine(), name, restRows)
		if err != nil {
			err = fillTable(ctx, db, s.engine(), name, 1) // the settings of a server are one row
		}
		if err != nil {
			return fmt.Errorf("fill %s: %w", name, err)
		}
	}
	return nil
}

func fillTable(ctx context.Context, db *sql.DB, engine, name string, count int) error {
	q := `SELECT name || ' ' || type FROM pragma_table_info('` + name + `')`
	if engine == enginePostgres {
		q = `SELECT column_name || ' ' || data_type FROM information_schema.columns WHERE table_schema = 'public' AND table_name = '` + name + `' ORDER BY ordinal_position`
	}
	columns, err := column(ctx, db, q)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i := 1; i <= count; i++ {
		into, values := make([]string, len(columns)), make([]string, len(columns))
		for c, col := range columns {
			n, kind, _ := strings.Cut(col, " ")
			into[c], values[c] = `"`+n+`"`, madeValue(n, strings.ToLower(kind), i)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`, name, strings.Join(into, ", "), strings.Join(values, ", "))); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// madeValue is a column's value in row i, as SQL.
func madeValue(name, kind string, i int) string {
	switch {
	case name == "used_at": // what was used is swept away at the next start
		return "NULL"
	case strings.Contains(kind, "bool"):
		return []string{"TRUE", "FALSE"}[i%2]
	case strings.Contains(kind, "int") && strings.HasSuffix(name, "_at"):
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
