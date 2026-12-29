// Before a purge forgets a file it looks for it in what is stored, not only in
// artifact_files: a use missing there must not cost a live artifact its file.

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// hashLen is the length of a file's hash in hex.
const hashLen = 64

// FilesInContent finds the given files in the versions and replies the owner
// has, deleted ones not purged yet included. It reads all of the owner's
// content that names files, so it belongs outside a write transaction;
// FilesInNewContent completes it inside one.
func FilesInContent(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, sha256s []string) (library.ContentFiles, error) {
	// The artifacts first: content that appears while this reads is in one of
	// these, or in one that FilesInNewContent will find new.
	artifacts, err := artifactsOf(ctx, q, d, owner)
	if err != nil {
		return library.ContentFiles{}, err
	}
	out := library.ContentFiles{Named: make(map[string][]string, len(sha256s)), Artifacts: artifacts}
	if len(sha256s) == 0 {
		return out, nil
	}
	for _, sha := range sha256s {
		out.Named[sha] = nil
	}
	err = searchContent(ctx, q, d, owner, nil, func(thread, sha string) {
		if threads, ok := out.Named[sha]; ok && !slices.Contains(threads, thread) {
			out.Named[sha] = append(threads, thread)
		}
	})
	return out, err
}

// FilesInNewContent returns which of the files are named by an artifact that
// was not there, or was deleted, when before was made. Only an import brings
// content whose files may not be on record, and it only adds artifacts, so in
// a transaction that has claimed the files this makes before complete. Files
// before didn't look for are looked for everywhere. It also returns the files
// a held copy names, and those a draft names in a spelling FileReferenced
// doesn't find.
func FilesInNewContent(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, sha256s []string, before library.ContentFiles) (map[string]bool, error) {
	out := map[string]bool{}
	if len(sha256s) == 0 {
		return out, nil
	}
	known, want := before.Artifacts, make(map[string]string, len(sha256s))
	for _, sha := range sha256s {
		want[sha] = sha
		if _, ok := before.Named[sha]; !ok {
			known = nil
		}
	}
	now, err := artifactsOf(ctx, q, d, owner)
	if err != nil {
		return nil, err
	}
	var fresh []string
	for id, deleted := range now {
		if was, ok := known[id]; !ok || was && !deleted {
			fresh = append(fresh, id)
		}
	}
	found := func(_, sha string) {
		// Store the candidate, not a substring that keeps a whole copy alive.
		if candidate, ok := want[sha]; ok {
			out[candidate] = true
		}
	}
	slices.Sort(fresh)
	for batch := range slices.Chunk(fresh, lockBatch) {
		if err := searchContent(ctx, q, d, owner, batch, found); err != nil {
			return nil, err
		}
	}
	if err := searchCopies(ctx, q, d, owner, sha256s, found); err != nil {
		return nil, err
	}
	drafts := `SELECT files FROM drafts WHERE owner_id = ` + placeholder(d, 1) + ` AND (` + escapesDigit(d, "files") + `)`
	return out, searchEscaped(ctx, q, owner, drafts, found)
}

// artifactsOf are the owner's artifacts with content, and whether each is
// deleted.
func artifactsOf(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID) (map[string]bool, error) {
	out := map[string]bool{}
	err := eachRow(ctx, q, `SELECT id, 0 FROM threads WHERE owner_id = `+placeholder(d, 1)+
		` UNION ALL SELECT artifact_id, 1 FROM deleted_artifacts WHERE owner_id = `+placeholder(d, 2),
		[]any{string(owner), string(owner)}, func(rows *sql.Rows) error {
			var id string
			var deleted int
			err := rows.Scan(&id, &deleted)
			out[id] = deleted == 1
			return err
		})
	if err != nil {
		return nil, kernel.Internal(err, "list artifacts")
	}
	return out, nil
}

// searchContent calls fn for every file hash the versions and replies of the
// owner's artifacts name anywhere: of those in ids, or of all.
func searchContent(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, ids []string, fn func(thread, sha string)) error {
	args := []any{string(owner)}
	live, deleted := "", ""
	if len(ids) > 0 {
		live = " AND id IN (" + marks(d, &args, ids) + ")"
	}
	args = append(args, string(owner))
	second := placeholder(d, len(args))
	if len(ids) > 0 {
		deleted = " AND artifact_id IN (" + marks(d, &args, ids) + ")"
	}
	artifacts := `(SELECT id FROM threads WHERE owner_id = ` + placeholder(d, 1) + live +
		` UNION ALL SELECT artifact_id FROM deleted_artifacts WHERE owner_id = ` + second + deleted + `) t`
	for _, query := range []string{
		`SELECT p.thread_id, a.file, a.data, a.view FROM ` + artifacts + ` JOIN posts p ON p.thread_id = t.id
JOIN attachments a ON a.post_id = p.id
WHERE a.file <> '' OR ` + mayName(d, "a.data") + ` OR ` + mayName(d, "a.view"),
		`SELECT r.thread_id, r.files, r.extra, '' FROM ` + artifacts + ` JOIN replies r ON r.thread_id = t.id
WHERE r.files <> '' OR ` + mayName(d, "r.extra"),
	} {
		err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
			var thread string
			var parts [3]string
			if err := rows.Scan(&thread, &parts[0], &parts[1], &parts[2]); err != nil {
				return err
			}
			for _, part := range parts {
				eachNamed(part, func(sha string) { fn(thread, sha) })
			}
			return nil
		})
		if err != nil {
			return kernel.Internal(err, "look for files in stored content")
		}
	}
	return nil
}

// NamedFiles are the files content names anywhere: what a copy holds.
func NamedFiles(content string) []string {
	var out []string
	eachNamed(content, func(sha string) { out = append(out, sha) })
	return out
}

// searchCopies checks the held files after the purge has claimed their records.
// For one file the database can stop at the first match. For a batch, stream
// the owner's copies once, including removed ones not emptied yet.
func searchCopies(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, shas []string, fn func(thread, sha string)) error {
	if len(shas) == 1 || slices.ContainsFunc(shas, func(s string) bool { return !media.ValidSHA256(s) }) {
		return searchCopiesByHash(ctx, q, d, owner, shas, fn)
	}
	query := `SELECT content FROM copies WHERE owner_id = ` + placeholder(d, 1) + ` AND octet_length(content) >= ` + placeholder(d, 2)
	err := eachRow(ctx, q, query, []any{string(owner), hashLen}, func(rows *sql.Rows) error {
		var text string
		if err := rows.Scan(&text); err != nil {
			return err
		}
		// LIKE also finds a hash inside a longer run. Only SQLite ignores case.
		found := func(sha string) { fn("", sha) }
		eachHexWindow(text, d == SQLite, found)
		if strings.Contains(text, `\u00`) {
			eachNamed(text, found)
		}
		return nil
	})
	if err != nil {
		return kernel.Internal(err, "look for files in copies")
	}
	return nil
}

func searchCopiesByHash(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, sha256s []string, fn func(thread, sha string)) error {
	for batch := range slices.Chunk(sha256s, lockBatch) {
		args := []any{string(owner)}
		query := `SELECT f.sha256 FROM files f WHERE f.owner_id = ` + placeholder(d, 1) + ` AND f.sha256 IN (` + marks(d, &args, batch) + `)
AND EXISTS (SELECT 1 FROM copies c WHERE c.owner_id = f.owner_id AND c.content LIKE '%' || f.sha256 || '%')`
		err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
			var sha string
			err := rows.Scan(&sha)
			fn("", sha)
			return err
		})
		if err != nil {
			return kernel.Internal(err, "look for files in copies")
		}
	}
	copies := `SELECT content FROM copies WHERE owner_id = ` + placeholder(d, 1) + ` AND (` + escapesDigit(d, "content") + `)`
	return searchEscaped(ctx, q, owner, copies, fn)
}

// searchEscaped reads only rows that escape a digit of a hash.
func searchEscaped(ctx context.Context, q Querier, owner kernel.OwnerID, query string, fn func(thread, sha string)) error {
	err := eachRow(ctx, q, query, []any{string(owner)}, func(rows *sql.Rows) error {
		var text string
		if err := rows.Scan(&text); err != nil {
			return err
		}
		eachNamed(text, func(sha string) { fn("", sha) })
		return nil
	})
	if err != nil {
		return kernel.Internal(err, "look for files in drafts and copies")
	}
	return nil
}

// mayName is the condition that col can name a file. A key that means
// "sha256" has these digits, whatever the case of its letters, or escapes one.
func mayName(d Dialect, col string) string {
	return col + ` LIKE '%256%' OR ` + escapesDigit(d, col)
}

// escapesDigit is the condition that col writes a hex digit as JSON may, such
// as \u0031 for 1.
func escapesDigit(d Dialect, col string) string {
	if d == Postgres {
		return col + ` ~ '\\u00(3[0-9]|6[1-6])'`
	}
	return col + ` GLOB '*\u003[0-9]*' OR ` + col + ` GLOB '*\u006[1-6]*'`
}

// ArtifactFiles are the files one artifact's versions and replies use, also
// those not on record in artifact_files, such as a file only the data of a
// filled template has.
func ArtifactFiles(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, id string) ([]string, error) {
	var out []string
	args := []any{id, string(owner)}
	where := `thread_id = ` + placeholder(d, 1) + ` AND owner_id = ` + placeholder(d, 2)
	err := eachRow(ctx, q, `SELECT a.file, a.data, a.view FROM attachments a WHERE a.post_id IN (SELECT id FROM posts WHERE `+where+`)`, args,
		func(rows *sql.Rows) error {
			var file, data, view string
			err := rows.Scan(&file, &data, &view)
			out = append(out, attachmentFiles(file, view)...)
			out = append(out, fileHashes(template.DataFiles(json.RawMessage(view), json.RawMessage(data)))...)
			return err
		})
	if err == nil {
		err = eachRow(ctx, q, `SELECT files FROM replies WHERE `+where+` AND files <> ''`, args, func(rows *sql.Rows) error {
			var files string
			err := rows.Scan(&files)
			out = append(out, replyFiles(files)...)
			return err
		})
	}
	if err != nil {
		return nil, kernel.Internal(err, "list the files an artifact uses")
	}
	return out, nil
}

// SentToOthers excludes files no version shows unless a reply sends them
// to this session. The file index also keeps files of replies taken back.
func SentToOthers(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, f library.FileFor) (bool, error) {
	args := []any{f.ThreadID, string(owner)}
	where := `thread_id = ` + placeholder(d, 1) + ` AND owner_id = ` + placeholder(d, 2)
	mine, posted := false, false
	err := eachRow(ctx, q, `SELECT session_id, files FROM replies WHERE `+where+` AND files <> ''`, args, func(rows *sql.Rows) error {
		var to, files string
		err := rows.Scan(&to, &files)
		if slices.Contains(replyFiles(files), f.SHA256) {
			mine = mine || to == f.SessionID
		}
		return err
	})
	// The files first: a filled template is long, and an artifact can have many.
	for _, col := range []string{"file", "view"} {
		if err != nil || mine || posted {
			break
		}
		query := `SELECT a.` + col + ` FROM attachments a WHERE a.post_id IN (SELECT id FROM posts WHERE ` + where + `) AND a.` + col + ` <> ''`
		err = eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
			var text string
			err := rows.Scan(&text)
			file, view := text, ""
			if col == "view" {
				file, view = "", text
			}
			posted = posted || slices.Contains(attachmentFiles(file, view), f.SHA256)
			return err
		})
	}
	if err != nil {
		return false, kernel.Internal(err, "look for whom a file was sent to")
	}
	return !mine && !posted, nil
}

// eachNamed calls fn for every file hash in s: as it is written, which needs no
// valid JSON, and as the JSON decoder ArtifactFiles uses reads it.
func eachNamed(s string, fn func(string)) {
	eachHash(s, fn)
	if !strings.Contains(s, `\u00`) {
		return // decoding changes no hash
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	for {
		token, err := dec.Token()
		if err != nil {
			return
		}
		if text, ok := token.(string); ok {
			eachHash(text, fn)
		}
	}
}

// eachHash calls fn for every run of exactly 64 lowercase hex digits in s.
func eachHash(s string, fn func(string)) {
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] >= 'a' && s[i] <= 'f') {
			continue
		}
		if i-start == hashLen {
			fn(s[start:i])
		}
		start = i + 1
	}
}
