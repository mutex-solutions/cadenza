package sqlstore

import "github.com/mutex-solutions/cadenza/internal/usecase/library"

// SharedPageSQL is the query for accepted copies as library rows: only the
// fields the row uses, with the copy's content JSON extracted by the engine
// so the whole content never crosses into Go.
func SharedPageSQL(d Dialect, owner string, after *library.Cursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	field := func(sqlite, postgres string) string {
		if d == Postgres {
			return postgres
		}
		return sqlite
	}
	title := field("COALESCE(json_extract(c.content, '$.title'), '')", "COALESCE(c.content::jsonb ->> 'title', '')")
	kind := field("COALESCE(json_extract(c.content, '$.kind'), '')", "COALESCE(c.content::jsonb ->> 'kind', '')")
	author := field("COALESCE(json_extract(c.content, '$.author'), '')", "COALESCE(c.content::jsonb ->> 'author', '')")
	version := field("CAST(COALESCE(json_extract(c.content, '$.version'), 0) AS BIGINT)",
		"COALESCE(CAST(NULLIF(c.content::jsonb ->> 'version', '') AS BIGINT), 0)")
	where := "r.person_id = " + b.arg(owner) + " AND r.state = 'accepted' AND c.removed_at IS NULL"
	if after != nil {
		where += " AND (c.updated_at < " + b.arg(after.UpdatedAt) + " OR (c.updated_at = " + b.arg(after.UpdatedAt) +
			" AND " + b.byteOrder("c.id") + " < " + b.byteOrderArg(after.ID) + "))"
	}
	sql := `SELECT c.id, c.slug, ` + title + `, ` + kind + `, ` + author + `, ` + version + `, c.created_at, c.updated_at
FROM copy_recipients r JOIN copies c ON c.id = r.copy_id
WHERE ` + where + `
ORDER BY c.updated_at DESC, ` + b.byteOrder("c.id") + ` DESC
LIMIT ` + b.arg(limit)
	return b.finish(sql), b.args
}
