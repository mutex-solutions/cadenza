// artifact_files says which artifacts use a stored file, and which files an
// agent that reads an artifact may download. Posting and replying write it.
// Here it is made again from the content itself, for an import and for servers
// that have content from before it was written completely.

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// attachmentFiles are the files a stored attachment shows, previews included.
// A template's data is left out: it is the agent's own words, and naming
// another artifact's file there must not give access to it.
func attachmentFiles(file, view string) []string {
	var refs []media.FileRef
	var f media.FileRef
	if file != "" && json.Unmarshal([]byte(file), &f) == nil {
		refs = append(refs, f)
	}
	if view != "" {
		refs = append(refs, template.ViewFiles(json.RawMessage(view))...)
	}
	return fileHashes(refs)
}

// replyFiles are the files of a stored reply, previews included.
func replyFiles(files string) []string {
	var refs []media.FileRef
	if files == "" || json.Unmarshal([]byte(files), &refs) != nil {
		return nil
	}
	return fileHashes(refs)
}

func fileHashes(refs []media.FileRef) []string {
	var out []string
	for _, r := range refs {
		if r.Block != nil {
			out = append(out, fileHashes(r.Related())...)
		}
		if r.Drawing != nil {
			out = append(out, fileHashes(r.Related())...)
			if r.Drawing.PNG != "" {
				out = append(out, r.Drawing.PNG)
			}
		}
		for _, sha := range []string{r.SHA256, r.PreviewSHA256} {
			if sha != "" {
				out = append(out, sha)
			}
		}
	}
	return out
}

// indexImport adds the artifact_files rows an export should have had: one for
// each file it brings that its versions and replies use.
func indexImport(byName map[string][]account.Row) {
	brought, have := map[string]bool{}, map[[2]string]bool{}
	for _, r := range byName["files"] {
		brought[text(r, "sha256")] = true
	}
	for _, r := range byName["artifact_files"] {
		have[[2]string{text(r, "sha256"), text(r, "thread_id")}] = true
	}
	add := func(threadID string, sha256s []string) {
		for _, sha := range sha256s {
			k := [2]string{sha, threadID}
			if threadID == "" || !brought[sha] || have[k] {
				continue
			}
			have[k] = true
			byName["artifact_files"] = append(byName["artifact_files"], account.Row{"sha256": sha, "thread_id": threadID})
		}
	}
	threads := map[string]string{}
	for _, r := range byName["posts"] {
		threads[text(r, "id")] = text(r, "thread_id")
	}
	for _, r := range byName["attachments"] {
		add(threads[text(r, "post_id")], attachmentFiles(text(r, "file"), text(r, "view")))
	}
	for _, r := range byName["replies"] {
		add(text(r, "thread_id"), replyFiles(text(r, "files")))
	}
}

func text(r account.Row, col string) string {
	s, _ := r[col].(string)
	return s
}

// indexBatch is how many attachments or replies the migration reads at once.
const indexBatch = 500

// foundFile is a file an artifact's content uses.
type foundFile struct{ owner, sha256, thread string }

// findFiles fills found_files, which the migration reads and drops, with the
// files every stored version and reply uses.
func findFiles(ctx context.Context, tx *sql.Tx, engine string) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE found_files (owner_id TEXT NOT NULL, sha256 TEXT NOT NULL, thread_id TEXT NOT NULL)`); err != nil {
		return err
	}
	d := SQLite
	if engine == "postgres" {
		d = Postgres
	}
	if err := findInAttachments(ctx, tx, d); err != nil {
		return err
	}
	return findInReplies(ctx, tx, d)
}

func findInAttachments(ctx context.Context, tx *sql.Tx, d Dialect) error {
	q := `SELECT a.post_id, a.idx, p.owner_id, p.thread_id, a.file, a.view FROM attachments a JOIN posts p ON p.id = a.post_id
WHERE (a.post_id, a.idx) > (` + placeholder(d, 1) + `, ` + placeholder(d, 2) + `) AND (a.file <> '' OR a.view LIKE '%sha256%')
ORDER BY a.post_id, a.idx LIMIT ` + placeholder(d, 3)
	postID, idx := "", int64(-1)
	for {
		n := 0
		var found []foundFile
		err := eachRow(ctx, tx, q, []any{postID, idx, indexBatch}, func(rows *sql.Rows) error {
			var owner, thread, file, view string
			if err := rows.Scan(&postID, &idx, &owner, &thread, &file, &view); err != nil {
				return err
			}
			n++
			for _, sha := range attachmentFiles(file, view) {
				found = append(found, foundFile{owner, sha, thread})
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := writeFound(ctx, tx, d, found); err != nil || n < indexBatch {
			return err
		}
	}
}

func findInReplies(ctx context.Context, tx *sql.Tx, d Dialect) error {
	q := `SELECT id, owner_id, thread_id, files FROM replies WHERE id > ` + placeholder(d, 1) + ` AND files <> '' ORDER BY id LIMIT ` + placeholder(d, 2)
	id := ""
	for {
		n := 0
		var found []foundFile
		err := eachRow(ctx, tx, q, []any{id, indexBatch}, func(rows *sql.Rows) error {
			var owner, thread, files string
			if err := rows.Scan(&id, &owner, &thread, &files); err != nil {
				return err
			}
			n++
			for _, sha := range replyFiles(files) {
				found = append(found, foundFile{owner, sha, thread})
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := writeFound(ctx, tx, d, found); err != nil || n < indexBatch {
			return err
		}
	}
}

// eachRow calls fn for every row of a query and closes it.
func eachRow(ctx context.Context, q Querier, query string, args []any, fn func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func writeFound(ctx context.Context, tx *sql.Tx, d Dialect, found []foundFile) error {
	for start := 0; start < len(found); start += indexBatch {
		var marks []string
		var args []any
		for _, f := range found[start:min(start+indexBatch, len(found))] {
			n := len(args)
			marks = append(marks, "("+placeholder(d, n+1)+", "+placeholder(d, n+2)+", "+placeholder(d, n+3)+")")
			args = append(args, f.owner, f.sha256, f.thread)
		}
		q := `INSERT INTO found_files (owner_id, sha256, thread_id) VALUES ` + strings.Join(marks, ", ") //nolint:gosec // only placeholders are joined; values are bound
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}
