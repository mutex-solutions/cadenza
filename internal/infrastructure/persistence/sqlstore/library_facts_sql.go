package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// The library facts that need arguments (see the fact constants in
// library_sql.go). Each subquery does not depend on the row, so the engine
// builds its set once per query and a row costs one lookup.

// starred is whether the owner starred the artifact.
func (b *sqlBuilder) starred(owner string) string {
	return "t.id IN (" + b.starredIDs(owner) + ")"
}

func (b *sqlBuilder) starredIDs(owner string) string {
	return "SELECT st.artifact_id FROM stars st WHERE st.owner_id = " + b.same(owner)
}

// needsYou counts the artifact once, however many questions and requests wait.
func (b *sqlBuilder) needsYou(owner string, now int64) string {
	return "(" + factAsked + " OR " + anyOf(func() string {
		return b.wantsReadIDs(owner, now) + " UNION ALL " + b.mentionIDs(owner)
	}) + ")"
}

// As in sharing.currentMention, a question can stop being actionable before
// its state changes: a direct invitation, a block or a new handle, for example.
// An address that was invited changes nothing (sharing.byName).
func (b *sqlBuilder) mentionIDs(owner string) string {
	return `SELECT sp.artifact_id FROM mentions sp
  JOIN share_profiles p ON p.owner_id = sp.person_id AND p.handle = sp.handle_text
  WHERE sp.owner_id = ` + b.same(owner) + ` AND sp.state = 'asked'
  AND NOT EXISTS (SELECT 1 FROM share_people h WHERE h.artifact_id = sp.artifact_id AND h.person_id = sp.person_id
    AND NOT (h.came_by = 'email' AND h.link_id <> '' AND (h.state IN ('invited', 'declined') OR h.state = 'removed'
      AND NOT EXISTS (SELECT 1 FROM share_links l WHERE l.id = h.link_id AND l.used_by = h.person_id))))` + shareChecks
}

func (b *sqlBuilder) wantsReadIDs(owner string, now int64) string {
	return "SELECT ar.artifact_id FROM access_requests ar WHERE ar.owner_id = " + b.same(owner) +
		" AND ar.status = '" + permissiondomain.RequestOpen + "' AND ar.expires_at > " + b.same(now)
}

// anyOf is whether the artifact is one of ids, for a query that asks it of
// the whole library: with no ids at all, as is usual, a row costs no lookup.
// ids is called twice; its values are bound once (see same).
func anyOf(ids func() string) string {
	return "(EXISTS (" + ids() + ") AND t.id IN (" + ids() + "))"
}

// public is whether anybody can open a public page of the artifact.
func (b *sqlBuilder) public(now int64) string {
	return `EXISTS (SELECT 1 FROM sent_copies sc WHERE sc.owner_id = t.owner_id AND sc.artifact_id = t.id
  AND ` + OpenPageSQL(b.same(now)) + `)`
}

// readable is whether agents can read the artifact beyond the level because
// the owner said so: a grant, or a Who can read this rule that opens it to
// agents (one machine or all agents). Like the Review all permissions list,
// it shows every explicit choice that lets agents in, even one the level
// already allows. An unpublished artifact no agent reads, whatever was chosen.
func (b *sqlBuilder) readable(owner string) string {
	return "(NOT t.unpublished AND (t.id IN (SELECT g.artifact_id FROM grants g WHERE g.owner_id = " + b.same(owner) + ")" +
		" OR t.id IN (SELECT aa.artifact_id FROM artifact_access aa WHERE aa.owner_id = " + b.same(owner) +
		" AND aa.rule IN ('" + permissiondomain.RuleMachine + "', '" + permissiondomain.RuleAllAgents + "'))))"
}

// madeBy is whether the artifact is the agent's own work, from any of its
// sessions: never the owner's, nor a copy.
func (b *sqlBuilder) madeBy(owner, agent string) string {
	return "(" + factAuthor + " = '" + permissiondomain.AuthorAgent + "' AND t.session_id IN (SELECT ss.id FROM agent_sessions ss WHERE ss.owner_id = " +
		b.same(owner) + " AND ss.agent = " + b.arg(agent) + "))"
}

// PeopleInSQL is the rows sp of share_people, under WHERE, of the people an
// artifact is opened to that can open it now, as ListSharePeople tells with
// closed. The row's sign and the filter Only you both ask it.
const PeopleInSQL = `share_people sp JOIN accounts m ON m.id = sp.person_id AND m.suspended_at IS NULL
WHERE sp.state = '` + librarydomain.ShareIn + `'
AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.owner_id AND b.person_id = sp.person_id)
AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.person_id AND b.person_id = sp.owner_id)`

// CopyStandsSQL is whether the row sc of sent_copies is a copy sent to people
// that still stands.
const CopyStandsSQL = `sc.audience <> '` + sharingdomain.AudiencePublic + `' AND sc.removed_at IS NULL AND sc.taken_down = 0`

// onlyYou is whether nobody but the owner can open the artifact, which is
// what its sign of one person says (rowAccess in usecase/library and seeOf in
// the apps): no agent, nobody it is opened to, no copy that stands, no open
// page. The owner's own work whose title agents see is not it. No subquery
// names a column of t: SQLite would run it once a row.
func (b *sqlBuilder) onlyYou(owner string, now int64) string {
	of := func(alias string) string { return alias + ".owner_id = " + b.same(owner) }
	return "(" + factAuthor + " <> '" + permissiondomain.AuthorShared + "'" +
		" AND t.id NOT IN (SELECT sc.artifact_id FROM sent_copies sc WHERE " + of("sc") + " AND " + OpenPageSQL(b.same(now)) + ")" +
		" AND t.id NOT IN (SELECT sc.artifact_id FROM sent_copies sc WHERE " + of("sc") + " AND " + CopyStandsSQL + ")" +
		" AND t.id NOT IN (SELECT sp.artifact_id FROM " + PeopleInSQL + " AND " + of("sp") + ")" +
		" AND (t.unpublished OR (t.id IN (SELECT aa.artifact_id FROM artifact_access aa WHERE " + of("aa") +
		" AND aa.hidden <> 0 AND aa.rule NOT IN ('" + permissiondomain.RuleMachine + "', '" + permissiondomain.RuleAllAgents + "'))" +
		" OR " + factAuthor + " = '" + permissiondomain.AuthorAgent + "' AND t.id IN (SELECT aa.artifact_id FROM artifact_access aa WHERE " + of("aa") +
		" AND aa.rule = '" + permissiondomain.RuleOwnerOnly + "'))" +
		" AND t.id NOT IN (SELECT g.artifact_id FROM grants g WHERE " + of("g") + ")))"
}
