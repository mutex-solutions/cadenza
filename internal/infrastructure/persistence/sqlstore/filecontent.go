// Before a purge forgets a file it looks for it in what is stored, not only in
// artifact_files: a use missing there must not cost a live artifact its file.

package sqlstore

import (
	"context"
	"database/sql"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// hashLen is the length of a file's hash in hex.
const hashLen = 64

// FilesInContent finds the given files in the versions and replies the owner
// has, deleted ones not purged yet included: for each file, the artifacts
// whose content names it anywhere. It reads all of the owner's content that
// names files, so it belongs outside a write transaction.
func FilesInContent(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, sha256s []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(sha256s) == 0 {
		return out, nil
	}
	want := make(map[string]bool, len(sha256s))
	for _, sha := range sha256s {
		want[sha] = true
	}
	artifacts := `(SELECT id FROM threads WHERE owner_id = ` + placeholder(d, 1) +
		` UNION ALL SELECT artifact_id FROM deleted_artifacts WHERE owner_id = ` + placeholder(d, 2) + `) t`
	for _, query := range []string{
		`SELECT p.thread_id, a.file, a.data, a.view FROM ` + artifacts + ` JOIN posts p ON p.thread_id = t.id
JOIN attachments a ON a.post_id = p.id
WHERE a.file <> '' OR a.data LIKE '%sha256%' OR a.view LIKE '%sha256%'`,
		`SELECT r.thread_id, r.files, r.extra, '' FROM ` + artifacts + ` JOIN replies r ON r.thread_id = t.id
WHERE r.files <> '' OR r.extra LIKE '%sha256%'`,
	} {
		err := eachRow(ctx, q, query, []any{string(owner), string(owner)}, func(rows *sql.Rows) error {
			var thread string
			var parts [3]string
			if err := rows.Scan(&thread, &parts[0], &parts[1], &parts[2]); err != nil {
				return err
			}
			for _, part := range parts {
				eachHash(part, func(sha string) {
					if want[sha] && !slices.Contains(out[sha], thread) {
						out[sha] = append(out[sha], thread)
					}
				})
			}
			return nil
		})
		if err != nil {
			return nil, kernel.Internal(err, "look for files in stored content")
		}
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
