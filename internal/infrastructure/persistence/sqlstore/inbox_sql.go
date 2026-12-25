// Question text and correction history for one inbox page.

package sqlstore

import "github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"

// InboxQuestionsSQL includes answers already delivered, even to a previous session.
func InboxQuestionsSQL(d Dialect, owner string, ids []string) (string, []any) {
	b := sqlBuilder{d: d}
	query := `SELECT q.id, q.text, q.details,
  (SELECT MIN(r.seq) FROM replies r WHERE r.owner_id = q.owner_id AND r.question_id = q.id AND r.kind = 'answer')
FROM questions q WHERE q.owner_id = ` + b.arg(owner) + ` AND q.id IN (` + b.list(ids) + `)`
	return b.finish(query), b.args
}

// MadeBySQL finds which of the artifacts ids an agent session made itself:
// the ones whose replies it gets while it lives, with nothing else to ask.
// Only the ids are conditions an index can serve: with the owner among
// them SQLite walks all of the owner's artifacts.
func MadeBySQL(d Dialect, owner, sessionID string, ids []string) (string, []any) {
	b := sqlBuilder{d: d}
	query := `SELECT x.id FROM (SELECT t.id, t.owner_id, t.session_id, t.author FROM threads t WHERE t.id IN (` + b.list(ids) + `)) x
WHERE x.owner_id || '' = ` + b.arg(owner) + ` AND x.session_id || '' = ` + b.arg(sessionID) + ` AND x.author <> '` + permissiondomain.AuthorOwner + `'`
	return b.finish(query), b.args
}
