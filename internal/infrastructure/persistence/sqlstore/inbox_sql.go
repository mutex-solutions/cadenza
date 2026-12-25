// Question text and correction history for one inbox page.

package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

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
// through: the latest sessions of the agent on the computer, each with where
// it works, when it started and when it last asked something it didn't take
// back (0 for never); once for each reply for that session nobody picked up
// in an artifact that is not archived, with the artifact and when the reply
// was sent. A session with none has one row with no artifact. The rows come
// in no order, and the caller puts the replies of an artifact together:
// grouping or sorting them here took SQLite longer than reading them.
func LeftUnreadSQL(d Dialect, owner, machineID, agent string, sessions int) (string, []any) {
	b := sqlBuilder{d: d}
	query := `SELECT s.id, s.cwd, s.repo, s.created_at, s.asked,
COALESCE(t.id, ''), COALESCE(t.title, ''), COALESCE(t.author, ''), COALESCE(t.kind, ''), COALESCE(t.machine_id, ''), COALESCE(t.session_id, ''),
COALESCE(t.created_at, 0), COALESCE(t.updated_at, 0), CASE WHEN t.unpublished THEN 1 ELSE 0 END, COALESCE(r.created_at, 0)
FROM (SELECT l.id, l.cwd, l.repo, l.created_at,
COALESCE((SELECT MAX(q.created_at) FROM questions q WHERE q.session_id = l.id AND q.status <> '` + librarydomain.QuestionWithdrawn + `'), 0) AS asked
FROM agent_sessions l WHERE l.machine_id = ` + b.arg(machineID) + ` AND l.agent = ` + b.arg(agent) + ` AND l.owner_id = ` + b.arg(owner) + `
ORDER BY l.created_at DESC LIMIT ` + b.arg(sessions) + `) s
LEFT JOIN replies r ON r.owner_id = ` + b.arg(owner) + ` AND r.session_id = s.id AND r.delivered_at IS NULL
LEFT JOIN threads t ON t.id = r.thread_id AND t.owner_id = ` + b.arg(owner) + ` AND t.status <> '` + librarydomain.ThreadArchived + `'`
	return b.finish(query), b.args
}
