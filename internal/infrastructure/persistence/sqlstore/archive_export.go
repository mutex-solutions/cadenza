package sqlstore

import (
	"context"
	"database/sql"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Querier runs a query: a database, a pool or a transaction.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// ExportRows passes every row the owner has in ArchiveTables to emit, a
// table at a time. Machines and sessions lose their key hashes.
func ExportRows(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, emit func(string, account.Row) error) error {
	for _, t := range ArchiveTables {
		if err := exportTable(ctx, q, d, t, owner, emit); err != nil {
			return err
		}
	}
	return nil
}

func hasColumn(cols []Column, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}

func exportTable(ctx context.Context, q Querier, d Dialect, t ArchiveTable, owner kernel.OwnerID, emit func(string, account.Row) error) error {
	all, err := Columns(ctx, q, d, t.Name)
	if err != nil {
		return err
	}
	cols := t.kept(all)
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = "x." + c.Name
	}
	colsSQL := strings.Join(names, ", ")
	query := "SELECT " + colsSQL + " FROM " + t.Name + " x WHERE x.owner_id = " + placeholder(d, 1)
	switch {
	case t.ViaPosts:
		// Posts and their attachments stay for a grace period after their
		// thread is deleted; an export must not carry them, or importing it
		// finds references to a thread the export lacks.
		query = "SELECT " + colsSQL + " FROM " + t.Name + " x JOIN posts p ON p.id = x.post_id" +
			" JOIN threads t ON t.id = p.thread_id AND t.owner_id = p.owner_id WHERE p.owner_id = " +
			placeholder(d, 1) + " ORDER BY x.post_id, x.idx"
	case hasColumn(cols, "thread_id"):
		query = "SELECT " + colsSQL + " FROM " + t.Name + " x JOIN threads t ON t.id = x.thread_id AND t.owner_id = x.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1)
	case hasColumn(cols, "artifact_id"):
		// A draft can be unattached (artifact_id ''); every other artifact_id
		// must name a thread this owner still has.
		query = "SELECT " + colsSQL + " FROM " + t.Name + " x LEFT JOIN threads t ON t.id = x.artifact_id AND t.owner_id = x.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1) + " AND (x.artifact_id = '' OR t.id IS NOT NULL)"
	}
	rows, err := q.QueryContext(ctx, query, string(owner))
	if err != nil {
		return kernel.Internal(err, "export %s", t.Name)
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRow(rows, cols)
		if err != nil {
			return kernel.Internal(err, "export %s", t.Name)
		}
		if t.Place != "" {
			r["key_hash"] = ""
		}
		if err := emit(t.Name, r); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return kernel.Internal(err, "export %s", t.Name)
	}
	return nil
}

// scanRow reads one row into a Row: text as strings, booleans as booleans
// whichever way the engine stores them.
func scanRow(rows *sql.Rows, cols []Column) (account.Row, error) {
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	r := make(account.Row, len(cols))
	for i, c := range cols {
		r[c.Name] = exportValue(vals[i], c.Bool)
	}
	return r, nil
}

func exportValue(v any, isBool bool) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case int64:
		if isBool {
			return x != 0
		}
	}
	return v
}
