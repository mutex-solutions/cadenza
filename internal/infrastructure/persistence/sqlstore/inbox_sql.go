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

// LeftUnreadSQL reads, in one statement, what an agent's empty inbox looks
// through: the window latest artifacts on the session's computer that are not
// archived, and of those another agent session made, its agent, folder and
// repository (found is 0 when the session is gone), when the latest reply for
// it that nobody picked up was sent (0 for none), and where the asking
// session itself works. The latest changed come first.
func LeftUnreadSQL(d Dialect, owner, machineID, sessionID string, window int) (string, []any) {
	b := sqlBuilder{d: d}
	query := `WITH w AS (SELECT t.id, t.title, t.session_id, t.author, t.created_at, t.unpublished, t.updated_at FROM threads t
WHERE t.owner_id = ` + b.arg(owner) + ` AND t.machine_id = ` + b.arg(machineID) + ` AND t.status <> 'archived'
ORDER BY t.updated_at DESC LIMIT ` + b.arg(window) + `)
SELECT w.id, w.title, w.session_id, w.created_at, CASE WHEN w.unpublished THEN 1 ELSE 0 END,
CASE WHEN s.id IS NULL THEN 0 ELSE 1 END, COALESCE(s.agent, ''), COALESCE(s.cwd, ''), COALESCE(s.repo, ''), COALESCE(s.created_at, 0),
COALESCE((SELECT MAX(r.created_at) FROM replies r WHERE r.thread_id = w.id AND r.session_id = w.session_id AND r.delivered_at IS NULL), 0),
COALESCE(me.cwd, ''), COALESCE(me.repo, '')
FROM w LEFT JOIN agent_sessions s ON s.id = w.session_id AND s.owner_id = ` + b.arg(owner) + `
LEFT JOIN agent_sessions me ON me.id = ` + b.arg(sessionID) + ` AND me.owner_id = ` + b.arg(owner) + `
WHERE w.author = '` + permissiondomain.AuthorAgent + `' AND w.session_id <> '' AND w.session_id <> ` + b.arg(sessionID) + `
ORDER BY w.updated_at DESC`
	return b.finish(query), b.args
}
