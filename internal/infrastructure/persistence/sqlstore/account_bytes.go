package sqlstore

import (
	"context"
	"database/sql"
)

// StoredBytesByAccount reports what each account stores to the admin list.
func StoredBytesByAccount(ctx context.Context, q Querier, d Dialect, report func(string, int64)) error {
	return eachRow(ctx, q, StoredBytesByAccountSQL(d), nil, func(rows *sql.Rows) error {
		var owner string
		var n int64
		if err := rows.Scan(&owner, &n); err != nil {
			return err
		}
		report(owner, n)
		return nil
	})
}

// StoredBytesByAccountSQL starts with the file origins, not every post on the
// server. An origin counts only while its account still has the artifact,
// including the time between deletion and purge. CROSS JOIN keeps SQLite
// looking up posts by artifact, even with no statistics on the settings.
func StoredBytesByAccountSQL(d Dialect) string {
	match, separator := `key GLOB '`+originPrefix+`*'`, `instr(pair, ':')`
	if d == Postgres {
		match, separator = `starts_with(key, '`+originPrefix+`')`, `strpos(pair, ':')`
	}
	// Keep SELECT first so Pools routes the query to a reader.
	origins := `(
  SELECT substr(pair, 1, cut - 1) AS owner_id, substr(pair, cut + 1) AS id
  FROM (
    SELECT pair, NULLIF(` + separator + `, 0) AS cut
    FROM (SELECT substr(key, length('` + originPrefix + `') + 1) AS pair FROM settings WHERE ` + match + `) AS pairs
  ) AS parts
)`
	return `SELECT owner_id, CAST(COALESCE(SUM(size), 0) AS BIGINT) AS n FROM (
  SELECT owner_id, size FROM files
  UNION ALL SELECT owner_id, octet_length(definition) AS size FROM templates
  UNION ALL SELECT owner_id, octet_length(definition) AS size FROM blocks
  UNION ALL SELECT o.owner_id, octet_length(p.summary) + octet_length(p.summary_html)
    + COALESCE((SELECT SUM(octet_length(a.data) + octet_length(a.view)) FROM attachments a WHERE a.post_id = p.id), 0) AS size
    FROM ` + origins + ` o CROSS JOIN posts p WHERE p.thread_id = o.id AND p.owner_id = o.owner_id AND (
      EXISTS (SELECT 1 FROM threads t WHERE t.id = o.id AND t.owner_id = o.owner_id)
      OR EXISTS (SELECT 1 FROM deleted_artifacts d WHERE d.owner_id = o.owner_id AND d.artifact_id = o.id))
) AS stored GROUP BY owner_id`
}
