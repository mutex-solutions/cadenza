// What one agent session may see and read, asked of the database: a page of
// it costs the same however many artifacts are hidden from the session.
//
// Each statement has permissiondomain.Policy's rules in SQL. The policy still
// decides every row it returns, so a difference could only leave one out.

package sqlstore

import (
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// agentRow are the columns of a listed artifact, the latest version last: the
// last post that is not only a question, 0 without one.
const agentRow = `t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, ''), COALESCE(s.agent, ''), t.post_count, t.open_questions, ` + latestVersion

const latestVersion = `CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
    ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END`

const agentRowJoins = `
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
`

// at is the numbered mark of a value (?3), bound once however often and in
// whatever order the query names it. A query uses either only these, or arg
// and same.
func (b *sqlBuilder) at(v any) string {
	if _, ok := b.said[v]; !ok {
		b.same(v)
	}
	return "?" + strconv.Itoa(b.said[v])
}

// own is an artifact the session made.
func (b *sqlBuilder) own(v permissiondomain.Viewer) string {
	return "(t.author = '" + permissiondomain.AuthorAgent + "' AND t.session_id = " + b.at(v.SessionID) + ")"
}

// among is that the artifact is one of those ids selects. PostgreSQL gets them
// as an array, or it would read every artifact there is to join them.
func (b *sqlBuilder) among(ids string) string {
	if b.d == Postgres {
		return "t.id = ANY(ARRAY(" + ids + "))"
	}
	return "t.id IN (" + ids + ")"
}

// openTo are the ids open to the session although they may be hidden: with a
// grant, by a rule for its computer, or because it made them.
func (b *sqlBuilder) openTo(v permissiondomain.Viewer) string {
	owner, session, machine := b.at(string(v.Owner)), b.at(v.SessionID), b.at(v.MachineID)
	return `SELECT g.artifact_id FROM grants g WHERE g.owner_id = ` + owner + ` AND g.subject_id IN (` + session + `, ` + machine + `)
    AND (g.scope = '` + permissiondomain.ScopeSession + `' AND g.subject_id = ` + session + ` OR g.scope = '` + permissiondomain.ScopeMachine + `' AND g.subject_id = ` + machine + `)
  UNION ALL SELECT x.artifact_id FROM artifact_access x WHERE x.owner_id = ` + owner + ` AND x.rule = '` + permissiondomain.RuleMachine + `' AND x.machine_id = ` + machine + `
  UNION ALL SELECT o.id FROM threads o WHERE o.session_id = ` + session + ` AND o.author = '` + permissiondomain.AuthorAgent + `'`
}

// seenBy is what the session may know exists.
func (b *sqlBuilder) seenBy(v permissiondomain.Viewer) string {
	return "NOT t.unpublished AND (NOT t.agents_hidden OR " + b.among(b.openTo(v)) + ")"
}

// readableBy is what the session may read without asking.
func (b *sqlBuilder) readableBy(v permissiondomain.Viewer) string {
	owner := b.at(string(v.Owner))
	// The artifact's setting, looked up by its key: PostgreSQL answers an EXISTS
	// here by reading every setting there is.
	setting := func(what, without string) string {
		return "COALESCE((SELECT " + what + " FROM artifact_access a WHERE a.owner_id = " + owner + " AND a.artifact_id = t.id), " + without + ")"
	}
	follow := "'" + permissiondomain.RuleFollow + "'"
	level := "COALESCE((SELECT l.level FROM access_levels l WHERE l.owner_id = " + owner + "), " + strconv.Itoa(int(permissiondomain.DefaultLevel)) + ")"
	is := func(l int) string { return level + " = " + strconv.Itoa(l) }
	return `NOT t.unpublished AND (` + b.among(b.openTo(v)) + `
  OR ` + setting("a.rule", follow) + ` = '` + permissiondomain.RuleAllAgents + `'
  OR ` + setting("a.rule", follow) + ` = ` + follow + ` AND ` + setting("a.hidden", "0") + ` = 0 AND (` + is(permissiondomain.LevelEverything) + `
    OR t.author = '` + permissiondomain.AuthorAgent + `' AND (` + is(permissiondomain.LevelAllAgents) + `
      OR ` + is(permissiondomain.LevelSameMachine) + ` AND t.machine_id = ` + b.at(v.MachineID) + `)))`
}

// newestFirst orders an agent's lists as the owner's library is ordered, also
// artifacts that changed in the same millisecond. The id is no term an index
// can serve: SQLite would take the owner's library's, with private artifacts.
func (b *sqlBuilder) newestFirst() string {
	return "t.updated_at DESC, " + b.byteOrder("(t.id || '')") + " DESC"
}

// AgentListSQL lists what the session may see, newest change first. What is
// hidden from every agent stands in no index the first part walks; the second
// starts from what is open to this session, so there the owner is no condition
// an index can serve (as in ContinuableSQL).
func AgentListSQL(d Dialect, v permissiondomain.Viewer, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	page := func(owner, where string) string {
		return `SELECT id FROM (SELECT t.id FROM threads t WHERE ` + owner + ` = ` + b.at(string(v.Owner)) + ` AND ` + where + ` AND NOT t.unpublished
  ORDER BY ` + b.newestFirst() + ` LIMIT ` + b.at(limit) + `) page`
	}
	query := `SELECT ` + agentRow + `
FROM threads t` + agentRowJoins + `WHERE ` + b.among(page("t.owner_id", "NOT t.agents_hidden")+`
UNION ALL `+page("t.owner_id || ''", "t.agents_hidden AND "+b.among(b.openTo(v)))) + `
ORDER BY ` + b.newestFirst() + ` LIMIT ` + b.at(limit)
	return b.finish(query), b.args
}

// ContinuableSQL lists the open artifacts the session may add versions to:
// the latest limit of its own, and those a grant lets it edit. The owner is no
// condition an index can serve: SQLite would walk all of the owner's artifacts.
func ContinuableSQL(d Dialect, v permissiondomain.Viewer, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	owner, session := b.at(string(v.Owner)), b.at(v.SessionID)
	open := " AND t.status <> '" + librarydomain.ThreadArchived + "'"
	query := `SELECT ` + agentRow + `
FROM threads t` + agentRowJoins + `WHERE t.id IN (
  SELECT id FROM (SELECT t.id FROM threads t WHERE t.owner_id = ` + owner + ` AND ` + b.own(v) + open + `
    ORDER BY ` + b.newestFirst() + ` LIMIT ` + b.at(limit) + `) own
  UNION ALL SELECT g.artifact_id FROM grants g WHERE g.owner_id = ` + owner + ` AND g.subject_id = ` + session + `
    AND g.scope = '` + permissiondomain.ScopeSession + `' AND g.can_edit)
AND t.owner_id || '' = ` + owner + open + `
ORDER BY ` + b.newestFirst()
	return b.finish(query), b.args
}

// news are the artifacts the session read that have a newer version since. Its
// own work is no news to it. What is hidden from it now goes first: that costs
// least to find out. CROSS JOIN keeps SQLite from starting with all of the
// owner's artifacts.
func (b *sqlBuilder) news(v permissiondomain.Viewer) string {
	return `FROM artifact_reads r CROSS JOIN threads t
WHERE t.id = r.artifact_id AND t.owner_id = r.owner_id AND r.owner_id = ` + b.at(string(v.Owner)) + ` AND r.session_id = ` + b.at(v.SessionID) + ` AND ` + b.seenBy(v) + `
  AND ` + latestVersion + ` > r.version AND NOT ` + b.own(v) + ` AND ` + b.readableBy(v)
}

// InboxStateSQL is the inbox's first read: the session's acknowledged cursor,
// 0 when unset, and whether AgentUpdatesSQL has anything.
func InboxStateSQL(d Dialect, v permissiondomain.Viewer) (string, []any) {
	b := &sqlBuilder{d: d}
	query := `SELECT COALESCE((SELECT c.acked_seq FROM session_cursors c WHERE c.session_id = ` + b.at(v.SessionID) + `), 0),
  CASE WHEN EXISTS (SELECT 1 ` + b.news(v) + `) THEN 1 ELSE 0 END`
	return b.finish(query), b.args
}

// AgentUpdatesSQL lists the news the session may read, newest change first,
// each with the version it knows and who wrote the latest one, by the handle
// the owner knows.
func AgentUpdatesSQL(d Dialect, v permissiondomain.Viewer, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	query := `SELECT ` + agentRow + `, r.version, COALESCE(v.author_id, ''), COALESCE(v.author_agent, ''), COALESCE(v.restored_from, 0), ` + knownHandle("t.owner_id", "h.owner_id", "h") + `
FROM (SELECT t.id AS artifact_id, r.version ` + b.news(v) + `
  ORDER BY t.updated_at DESC, t.id DESC LIMIT ` + b.at(limit) + `) r
JOIN threads t ON t.id = r.artifact_id` + agentRowJoins + `LEFT JOIN posts v ON v.owner_id = t.owner_id AND v.thread_id = t.id AND v.seq = ` + latestVersion + `
LEFT JOIN share_profiles h ON h.owner_id = v.author_id
ORDER BY t.updated_at DESC, t.id DESC`
	return b.finish(query), b.args
}

// FileThreadsSQL lists the artifacts that hold a file and that the session may
// see, by id after the id after.
func FileThreadsSQL(d Dialect, v permissiondomain.Viewer, sha256, after string, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	query := `SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.author, t.unpublished
FROM artifact_files f CROSS JOIN threads t
WHERE t.id = f.thread_id AND t.owner_id = f.owner_id AND f.owner_id = ` + b.at(string(v.Owner)) + ` AND f.sha256 = ` + b.at(sha256) + ` AND f.thread_id > ` + b.at(after) + ` AND ` + b.seenBy(v) + `
ORDER BY f.thread_id LIMIT ` + b.at(limit)
	return b.finish(query), b.args
}

// PolicyRowsSQL is the query PolicyRows for many artifacts at once.
func PolicyRowsSQL(d Dialect, v permissiondomain.Viewer, ids []string) (string, []any) {
	b := &sqlBuilder{d: d}
	owner, session, machine := b.at(string(v.Owner)), b.at(v.SessionID), b.at(v.MachineID)
	marks := make([]string, len(ids))
	for i, id := range ids {
		marks[i] = b.at(id)
	}
	in := " IN (" + strings.Join(marks, ", ") + ")"
	query := `SELECT 'level', '', '', agents_edit, '', '', '', level, 0 FROM access_levels WHERE owner_id = ` + owner + `
UNION ALL SELECT 'setting', s.artifact_id, '', s.rule, s.machine_id, '', '', s.hidden, 0
FROM artifact_access s WHERE s.owner_id = ` + owner + ` AND s.artifact_id` + in + `
UNION ALL SELECT 'grant', g.artifact_id, g.id, g.scope, g.subject_id, g.origin, g.request_id, g.created_at, CASE WHEN g.can_edit THEN 1 ELSE 0 END
FROM grants g WHERE g.owner_id = ` + owner + ` AND g.artifact_id` + in + `
  AND (g.scope = 'session' AND g.subject_id = ` + session + ` OR g.scope = 'machine' AND g.subject_id = ` + machine + `)
UNION ALL SELECT 'refused', x.artifact_id, '', '', x.session_id, '', '', 0, 0
FROM access_requests x WHERE x.owner_id = ` + owner + ` AND x.session_id = ` + session + ` AND x.artifact_id` + in + ` AND x.status = 'denied' AND x.wants = 'edit'`
	return b.finish(query), b.args
}
