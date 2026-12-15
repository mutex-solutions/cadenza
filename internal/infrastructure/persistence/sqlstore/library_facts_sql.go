package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// The library facts that need arguments (see the fact constants in
// library_sql.go). Each subquery does not depend on the row, so the engine
// builds its set once per query and a row costs one lookup.

// starred is whether the owner starred the artifact.
func (b *sqlBuilder) starred(owner string) string {
	return "t.id IN (SELECT st.artifact_id FROM stars st WHERE st.owner_id = " + b.arg(owner) + ")"
}

// needsYou is whether the artifact waits on the owner: an open question, or
// an agent's access request that is open and has not run out by now (unix
// milliseconds; requests expire lazily, so an open one may be past its
// time). Approvals and publish requests join it as their tables arrive.
func (b *sqlBuilder) needsYou(owner string, now int64) string {
	return "(t.open_questions > 0 OR t.id IN (SELECT ar.artifact_id FROM access_requests ar WHERE ar.owner_id = " + b.arg(owner) +
		" AND ar.status = '" + permissiondomain.RequestOpen + "' AND ar.expires_at > " + b.arg(now) + "))"
}

// readable is whether agents can read the artifact beyond the level because
// the owner said so (R17, R80): a grant, or a Who can read this rule that
// opens it to agents (one machine or all agents). Following the level adds
// nothing, and Only you narrows it. Whether a machine rule happens to match
// what the level already allows is not checked: like the Review all
// permissions list, this shows every explicit choice that lets agents in.
func (b *sqlBuilder) readable(owner string) string {
	return "(t.id IN (SELECT g.artifact_id FROM grants g WHERE g.owner_id = " + b.arg(owner) + ")" +
		" OR t.id IN (SELECT aa.artifact_id FROM artifact_access aa WHERE aa.owner_id = " + b.arg(owner) +
		" AND aa.rule IN ('" + permissiondomain.RuleMachine + "', '" + permissiondomain.RuleAllAgents + "')))"
}
