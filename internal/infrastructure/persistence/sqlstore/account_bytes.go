package sqlstore

// TextBytesByAccountSQL is what the texts of each account take, and how much of
// it is templates and blocks. FileBytes reads it for the admin list.
//
// It starts with the file origins, not every post on the
// server. An origin counts only while its account still has the artifact,
// including the time between deletion and purge. CROSS JOIN keeps SQLite
// looking up posts by artifact, even with no statistics on the settings.
func TextBytesByAccountSQL(d Dialect) string {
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
	return `SELECT owner_id, CAST(COALESCE(SUM(size), 0) AS BIGINT) AS n, CAST(COALESCE(SUM(definition), 0) AS BIGINT) AS definitions FROM (
  SELECT owner_id, octet_length(definition) AS size, octet_length(definition) AS definition FROM templates
  UNION ALL SELECT owner_id, octet_length(definition) AS size, octet_length(definition) AS definition FROM blocks
  UNION ALL SELECT o.owner_id, octet_length(p.summary) + octet_length(p.summary_html)
    + COALESCE((SELECT SUM(octet_length(a.data) + octet_length(a.view)) FROM attachments a WHERE a.post_id = p.id), 0) AS size, 0 AS definition
    FROM ` + origins + ` o CROSS JOIN posts p WHERE p.thread_id = o.id AND p.owner_id = o.owner_id AND (
      EXISTS (SELECT 1 FROM threads t WHERE t.id = o.id AND t.owner_id = o.owner_id)
      OR EXISTS (SELECT 1 FROM deleted_artifacts d WHERE d.owner_id = o.owner_id AND d.artifact_id = o.id))
) AS stored GROUP BY owner_id`
}
