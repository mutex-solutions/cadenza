// What the database knows about stored files, for the report of files nothing
// uses and for the last check before a file's bytes are deleted. A file counts
// as named when its hash stands anywhere in any table, whoever's row it is and
// however it is spelled: only reports and the tables that are the file
// bookkeeping itself are not read. So a use that no index has, and a table added
// later, still keep a file. What can't be read is an error, never an answer.

package sqlstore

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// fileBookkeeping are the tables that say a file is stored, not that
// something uses it.
var fileBookkeeping = map[string]bool{
	"files": true, "file_uploads": true, "upload_grants": true, "pending_file_deletions": true, "schema_migrations": true,
}

// reportTables hold words about shared copies: an address, what somebody wrote,
// the text at that moment. They stay after a report is settled and show no
// file: while a report is open, the reported copy keeps its own content.
var reportTables = map[string]bool{"reports": true, "account_reports": true}

// FileTraces reads the records, upload grants and pending deletions, then
// looks in every other table for those files and the ones in also. q must be
// a snapshot, so that all of it is true at one moment.
func FileTraces(ctx context.Context, q Querier, d Dialect, also []string) (files.Traces, error) {
	t := files.Traces{Posted: map[string]time.Time{}}
	want := map[string]bool{}
	for _, sha := range also {
		want[sha] = true
	}
	err := eachRow(ctx, q, `SELECT owner_id, sha256, size, created_at FROM files ORDER BY sha256, owner_id`, nil, func(rows *sql.Rows) error {
		var owner string
		var r files.RecordTrace
		var at int64
		err := rows.Scan(&owner, &r.SHA256, &r.Size, &at)
		r.Owner, r.At = kernel.OwnerID(owner), kernel.FromMillis(at)
		t.Records, want[r.SHA256] = append(t.Records, r), true
		return err
	})
	if err != nil {
		return files.Traces{}, kernel.Internal(err, "read the file records")
	}
	err = eachRow(ctx, q, `SELECT sha256, MAX(created_at) FROM file_uploads GROUP BY sha256`, nil, func(rows *sql.Rows) error {
		var sha string
		var at int64
		err := rows.Scan(&sha, &at)
		t.Posted[sha] = kernel.FromMillis(at)
		return err
	})
	if err != nil {
		return files.Traces{}, kernel.Internal(err, "read when files were posted")
	}
	err = eachRow(ctx, q, `SELECT owner_id, sha256, upload_id, created_at FROM upload_grants ORDER BY sha256, owner_id`, nil,
		func(rows *sql.Rows) error {
			var owner string
			var g files.GrantTrace
			var at int64
			err := rows.Scan(&owner, &g.SHA256, &g.UploadID, &at)
			g.Owner, g.At = kernel.OwnerID(owner), kernel.FromMillis(at)
			t.Grants, want[g.SHA256] = append(t.Grants, g), true
			return err
		})
	if err != nil {
		return files.Traces{}, kernel.Internal(err, "read the upload grants")
	}
	err = eachRow(ctx, q, `SELECT sha256 FROM pending_file_deletions ORDER BY sha256`, nil, func(rows *sql.Rows) error {
		var sha string
		err := rows.Scan(&sha)
		t.Pending, want[sha] = append(t.Pending, sha), true
		return err
	})
	if err != nil {
		return files.Traces{}, kernel.Internal(err, "read the pending file deletions")
	}
	t.Named, err = filesNamed(ctx, q, d, want)
	if err != nil {
		return files.Traces{}, err
	}
	return t, nil
}

// FilesNamed returns which of the files anything stored names, in any account
// and any spelling. It reads the whole database at one moment.
func FilesNamed(ctx context.Context, p *Pools, d Dialect, sha256s []string) (named map[string]bool, err error) {
	want := make(map[string]bool, len(sha256s))
	for _, sha := range sha256s {
		want[sha] = true
	}
	err = p.ReadSnapshot(ctx, d, func(q Querier) error {
		if err := refuseHiddenRows(ctx, q, d); err != nil {
			return err
		}
		named, err = filesNamed(ctx, q, d, want)
		return err
	})
	return named, err
}

// refuseHiddenRows makes rows that a policy hides from the database user an
// error in the rest of q's transaction, instead of leaving them out.
func refuseHiddenRows(ctx context.Context, q Querier, d Dialect) error {
	if d != Postgres {
		return nil
	}
	err := eachRow(ctx, q, `SELECT set_config('row_security', 'off', true)`, nil, func(*sql.Rows) error { return nil })
	if err != nil {
		return kernel.Internal(err, "begin reading")
	}
	return nil
}

// filesNamed looks for the wanted files in everything stored but
// fileBookkeeping and reportTables.
func filesNamed(ctx context.Context, q Querier, d Dialect, want map[string]bool) (map[string]bool, error) {
	named := map[string]bool{}
	tables, err := tableNames(ctx, q, d)
	if err != nil {
		return nil, kernel.Internal(err, "list the tables")
	}
	found := func(sha string) {
		if want[sha] {
			named[sha] = true
		}
	}
	for _, table := range tables {
		if fileBookkeeping[table] || reportTables[table] {
			continue
		}
		if err := scanTable(ctx, q, table, found); err != nil {
			return nil, kernel.Internal(err, "look for files in %s", table)
		}
	}
	return named, nil
}

// tableNames are all tables with rows of their own, those the database user
// may not read included: reading them then fails. SQLite's search index is
// a virtual table that can't be read row by row; its words come from rows
// that are read, and the tables it keeps them in are read too.
func tableNames(ctx context.Context, q Querier, d Dialect) ([]string, error) {
	query := `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT GLOB 'sqlite_*'
AND sql NOT LIKE 'CREATE VIRTUAL TABLE%' ORDER BY name`
	if d == Postgres {
		// Unqualified queries can read tables later on the search path,
		// even when the first schema is empty. Scan the same visible tables.
		query = `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p') AND n.nspname = ANY(current_schemas(false))
AND pg_table_is_visible(c.oid) ORDER BY c.relname`
	}
	var out []string
	err := eachRow(ctx, q, query, nil, func(rows *sql.Rows) error {
		var name string
		err := rows.Scan(&name)
		out = append(out, name)
		return err
	})
	return out, err
}

// scanTable calls fn for every file hash in any text of any row of table,
// a name read from the schema and quoted.
func scanTable(ctx context.Context, q Querier, table string, fn func(string)) error {
	rows, err := q.QueryContext(ctx, `SELECT * FROM "`+strings.ReplaceAll(table, `"`, `""`)+`"`)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	vals, ptrs := make([]sql.RawBytes, len(cols)), make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		for _, v := range vals {
			if len(v) >= hashLen {
				eachSpelledHash(string(v), fn)
			}
		}
	}
	return rows.Err()
}

// eachSpelledHash calls fn, in lowercase, for every 64 hex digits in a row in
// s: in either case, inside a longer run of digits too, and with digits
// written as JSON may escape them (\u0031 for 1), however often the text was
// quoted again. After a few rounds one round decodes all that is left, so that
// text made of escapes can't keep the report busy.
func eachSpelledHash(s string, fn func(string)) {
	for round := 1; ; round++ {
		eachHexWindow(s, true, fn)
		plain := unescapeDigits(s, round == 8)
		if plain == s {
			return
		}
		s = plain
	}
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func eachHexWindow(s string, fold bool, fn func(string)) {
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && isHex(s[i]) {
			continue
		}
		if i-start >= hashLen {
			run := s[start:i]
			if fold {
				run = strings.ToLower(run)
			}
			for j := 0; j+hashLen <= len(run); j++ {
				fn(run[j : j+hashLen])
			}
		}
		start = i + 1
	}
}

// unescapeDigits writes every \u00XX in s as the character it stands for, a
// digit without the backslashes before it: quoting the text again doubles
// those. With all it also decodes the escapes that decoding makes.
func unescapeDigits(s string, all bool) string {
	if !strings.Contains(s, `u00`) {
		return s
	}
	out := make([]byte, 0, len(s))
	asWritten := 0 // how many bytes at the end of out stand in s like that
	for i := range len(s) {
		out = append(out, s[i])
		asWritten++
		for (all || asWritten >= escapeLen) && endsInEscape(out) {
			c := hexVal(out[len(out)-2])<<4 | hexVal(out[len(out)-1])
			out, asWritten = out[:len(out)-escapeLen], 0
			for isHex(c) && len(out) > 0 && out[len(out)-1] == '\\' {
				out = out[:len(out)-1]
			}
			out = append(out, c)
		}
	}
	return string(out)
}

const escapeLen = len(`\u00XX`)

func endsInEscape(b []byte) bool {
	n := len(b)
	return n >= escapeLen && string(b[n-escapeLen:n-2]) == `\u00` && isHex(b[n-2]) && isHex(b[n-1])
}

func hexVal(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// SnapshotFileTraces is FileTraces on db as it is at one moment.
func SnapshotFileTraces(ctx context.Context, db *sql.DB, d Dialect, engine string, also []string) (t files.Traces, err error) {
	err = Snapshot(ctx, db, d, engine, func(q Querier) error {
		t, err = FileTraces(ctx, q, d, also)
		return err
	})
	return t, err
}

// Snapshot runs read on db as it is at one moment, for reading only. It
// refuses a database whose schema is not this build's: its tables may say
// something else than this code reads from them.
func Snapshot(ctx context.Context, db *sql.DB, d Dialect, engine string, read func(Querier) error) error {
	opts := &sql.TxOptions{ReadOnly: true}
	if d == Postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return kernel.Internal(err, "begin reading")
	}
	defer func() { _ = tx.Rollback() }()
	if err := refuseHiddenRows(ctx, tx, d); err != nil {
		return err
	}
	// The first read fixes the moment.
	have, err := SchemaVersion(ctx, tx)
	if err != nil {
		return kernel.Internal(err, "read the schema version")
	}
	want, err := LatestVersion(engine)
	if err != nil {
		return kernel.Internal(err, "read the schema version")
	}
	if have != want {
		return kernel.Conflict("the database is at schema version %d and this cadenza-server at %d", have, want).
			WithFix("run the command with the same version as the server, after the server started once")
	}
	return read(tx)
}
