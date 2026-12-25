// Question text and correction history for one inbox page.

package sqlstore

// InboxQuestionsSQL includes answers already delivered, even to a previous session.
func InboxQuestionsSQL(d Dialect, owner string, ids []string) (string, []any) {
	b := sqlBuilder{d: d}
	query := `SELECT q.id, q.text, q.details,
  (SELECT MIN(r.seq) FROM replies r WHERE r.owner_id = q.owner_id AND r.question_id = q.id AND r.kind = 'answer')
FROM questions q WHERE q.owner_id = ` + b.arg(owner) + ` AND q.id IN (` + b.list(ids) + `)`
	return b.finish(query), b.args
}
