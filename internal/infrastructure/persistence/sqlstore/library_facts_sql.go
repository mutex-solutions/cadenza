package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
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

// needsYou is whether the artifact waits on the owner: an open question, or
// an agent's access request that is open and has not run out by now (unix
// milliseconds; requests expire lazily, so an open one may be past its
// time).
func (b *sqlBuilder) needsYou(owner string, now int64) string {
	return "(" + factAsked + " OR t.id IN (" + b.wantsReadIDs(owner, now) + "))"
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

// readable is whether agents can read the artifact beyond the level because
// the owner said so: a grant, or a Who can read this rule that opens it to
// agents (one machine or all agents). Like the Review all permissions list,
// it shows every explicit choice that lets agents in, even one the level
// already allows.
func (b *sqlBuilder) readable(owner string) string {
	return "(t.id IN (SELECT g.artifact_id FROM grants g WHERE g.owner_id = " + b.same(owner) + ")" +
		" OR t.id IN (SELECT aa.artifact_id FROM artifact_access aa WHERE aa.owner_id = " + b.same(owner) +
		" AND aa.rule IN ('" + permissiondomain.RuleMachine + "', '" + permissiondomain.RuleAllAgents + "')))"
}
