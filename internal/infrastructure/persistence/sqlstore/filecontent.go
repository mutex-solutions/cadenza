// Before a purge forgets a file it looks for it in what is stored, not only in
// artifact_files: a use missing there must not cost a live artifact its file.

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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
// before didn't look for are looked for everywhere.
func FilesInNewContent(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, sha256s []string, before library.ContentFiles) (map[string]bool, error) {
	out := map[string]bool{}
	if len(sha256s) == 0 {
		return out, nil
	}
	known, want := before.Artifacts, make(map[string]bool, len(sha256s))
	for _, sha := range sha256s {
		want[sha] = true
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
	slices.Sort(fresh)
	for batch := range slices.Chunk(fresh, lockBatch) {
		err := searchContent(ctx, q, d, owner, batch, func(_, sha string) {
			if want[sha] {
				out[sha] = true
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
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
WHERE a.file <> '' OR a.data LIKE '%sha256%' OR a.view LIKE '%sha256%'`,
		`SELECT r.thread_id, r.files, r.extra, '' FROM ` + artifacts + ` JOIN replies r ON r.thread_id = t.id
WHERE r.files <> '' OR r.extra LIKE '%sha256%'`,
	} {
		err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
			var thread string
			var parts [3]string
			if err := rows.Scan(&thread, &parts[0], &parts[1], &parts[2]); err != nil {
				return err
			}
			for _, part := range parts {
				eachHash(part, func(sha string) { fn(thread, sha) })
			}
			return nil
		})
		if err != nil {
			return kernel.Internal(err, "look for files in stored content")
		}
	}
	return nil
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
