// Delete the agent sessions a clean-up found, however many, in one statement.

package sqlstore

// DeleteSessionsSQL deletes the sessions ids names that were still not used
// since before.
func DeleteSessionsSQL(d Dialect, ids []string, before int64) (string, []any) {
	b := sqlBuilder{d: d}
	query := "DELETE FROM agent_sessions WHERE id IN (" + b.readerIDs(ids) + ") AND last_used_at < " + b.arg(before)
	return b.finish(query), b.args
}
