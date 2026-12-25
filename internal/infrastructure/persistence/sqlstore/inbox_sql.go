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
//
// Each row also says whether the session is live: not revoked, its machine
// not removed, used after since. So one read decides all of them.
func MadeBySQL(d Dialect, owner, sessionID string, since int64, ids []string) (string, []any) {
	b := sqlBuilder{d: d}
	live := `(SELECT COUNT(*) FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.owner_id = ` + b.arg(owner) + ` AND s.id = ` + b.arg(sessionID) + ` AND s.revoked_at IS NULL AND m.removed_at IS NULL AND s.last_used_at > ` + b.arg(since) + `)`
	query := `SELECT x.id, ` + live + ` FROM (SELECT t.id, t.owner_id, t.session_id, t.author FROM threads t WHERE t.id IN (` + b.list(ids) + `)) x
WHERE x.owner_id || '' = ` + b.arg(owner) + ` AND x.session_id || '' = ` + b.arg(sessionID) + ` AND x.author <> '` + permissiondomain.AuthorOwner + `'`
	return b.finish(query), b.args
}
