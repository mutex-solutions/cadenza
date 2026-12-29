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
// table at a time, then where its artifacts came from. Machines and sessions lose their key hashes.
func ExportRows(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, emit func(string, account.Row) error) error {
	columns, err := archiveColumns(ctx, q, d)
	if err != nil {
		return err
	}
	for _, t := range ArchiveTables {
		if err := t.exportRows(ctx, q, d, columns[t.Name], owner, emit); err != nil {
			return err
		}
	}
	return exportOrigins(ctx, q, d, owner, emit)
}

func hasColumn(cols []Column, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}

func (t ArchiveTable) exportRows(ctx context.Context, q Querier, d Dialect, all []Column, owner kernel.OwnerID, emit func(string, account.Row) error) error {
	cols := t.kept(all)
	if t.carriesCredit() {
		cols = append(cols, Column{Name: otherAuthor, Bool: true})
	}
	query := exportQuery(t, cols, d)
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
		if t.carriesCredit() && r[otherAuthor] == false {
			delete(r, otherAuthor)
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

func exportQuery(t ArchiveTable, cols []Column, d Dialect) string {
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = "x." + c.Name
		if t.carriesCredit() && c.Name == otherAuthor {
			names[i] = "(x.author_id <> '' OR x.author_agent <> '')"
		}
	}
	colsSQL := strings.Join(names, ", ")
	switch {
	case t.Name == "reply_grants":
		// A reply grant link has no thread or artifact column of its own; it
		// stays only while its reply's thread and its grant's artifact remain.
		return "SELECT " + colsSQL + " FROM reply_grants x" +
			" JOIN replies r ON r.id = x.reply_id AND r.owner_id = x.owner_id" +
			" JOIN threads t ON t.id = r.thread_id AND t.owner_id = r.owner_id" +
			" JOIN grants g ON g.id = x.grant_id AND g.owner_id = x.owner_id" +
			" JOIN threads gt ON gt.id = g.artifact_id AND gt.owner_id = g.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1)
	case t.Name == "grants":
		// A grant's reply_id is only its origin history: keep the grant but
		// clear the id when the reply or its thread is no longer exported.
		selected := append([]string(nil), names...)
		for i, c := range cols {
			if c.Name == "reply_id" {
				selected[i] = "CASE WHEN rt.id IS NULL THEN '' ELSE x.reply_id END"
			}
		}
		return "SELECT " + strings.Join(selected, ", ") + " FROM grants x" +
			" LEFT JOIN threads t ON t.id = x.artifact_id AND t.owner_id = x.owner_id" +
			" LEFT JOIN replies r ON r.id = x.reply_id AND r.owner_id = x.owner_id" +
			" LEFT JOIN threads rt ON rt.id = r.thread_id AND rt.owner_id = r.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1) + " AND (x.artifact_id = '' OR t.id IS NOT NULL)"
	case t.ViaPosts:
		// Posts and their attachments stay for a grace period after their
		// thread is deleted; an export must not carry them, or importing it
		// finds references to a thread the export lacks.
		return "SELECT " + colsSQL + " FROM " + t.Name + " x JOIN posts p ON p.id = x.post_id" +
			" JOIN threads t ON t.id = p.thread_id AND t.owner_id = p.owner_id WHERE p.owner_id = " +
			placeholder(d, 1) + " ORDER BY x.post_id, x.idx"
	case hasColumn(cols, "thread_id"):
		own := ""
		if t.OwnOnly {
			own = " AND x.author_id = ''"
		}
		return "SELECT " + colsSQL + " FROM " + t.Name + " x JOIN threads t ON t.id = x.thread_id AND t.owner_id = x.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1) + own
	case hasColumn(cols, "artifact_id"):
		// A draft can be unattached (artifact_id ''); every other artifact_id
		// must name a thread this owner still has.
		return "SELECT " + colsSQL + " FROM " + t.Name + " x LEFT JOIN threads t ON t.id = x.artifact_id AND t.owner_id = x.owner_id" +
			" WHERE x.owner_id = " + placeholder(d, 1) + " AND (x.artifact_id = '' OR t.id IS NOT NULL)"
	}
	return "SELECT " + colsSQL + " FROM " + t.Name + " x WHERE x.owner_id = " + placeholder(d, 1)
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
