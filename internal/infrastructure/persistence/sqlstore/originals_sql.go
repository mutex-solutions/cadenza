package sqlstore

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The lists of what other people opened to a person: artifacts themselves
// (originals), not copies. They start at the person's own rows of
// share_people, so they cost what the person was given, whatever else the
// server holds.

// originals joins a person's rows (sp) to the artifacts (t).
const originals = "share_people sp JOIN threads t ON t.id = sp.artifact_id AND t.owner_id = sp.owner_id"

// originalsMarked joins the person's own marks (k) to originals.
const originalsMarked = originals + " LEFT JOIN member_marks k ON k.artifact_id = sp.artifact_id AND k.person_id = sp.person_id"

// opensFor is ReachShared's conditions (queries/sharedoriginals.sql) for all
// of a person's rows, but for the state: a list names what opens and nothing
// else. A condition added to one of the two belongs in the other.
func (b *sqlBuilder) opensFor(person string) string {
	return "sp.person_id = " + b.same(person) + " AND sp.owner_id <> sp.person_id AND sp.role IN ('" + librarydomain.RoleView + "', '" + librarydomain.RoleEdit + "')" + shareChecks
}

// shareChecks applies to a membership or a proposed invitation (sp).
const shareChecks = ownerChecks + `
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.person_id AND b.person_id = sp.owner_id)`

// ownerChecks is shareChecks without what the owner may not learn: that the
// person blocked them.
const ownerChecks = `
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = sp.owner_id AND a.suspended_at IS NULL)
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = sp.person_id AND a.suspended_at IS NULL)
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.owner_id AND b.person_id = sp.person_id)
  AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = sp.artifact_id)`

const letIn = " AND sp.state = '" + librarydomain.ShareIn + "'"

// SharedOriginalsSQL is what was opened to person and what they are invited
// to, from one owner or from anyone (""), last received first.
func SharedOriginalsSQL(d Dialect, person, from string, now time.Time, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	runs := func(ends string) string {
		return "(" + ends + " = 0 OR " + ends + " > " + b.same(kernel.Millis(now)) + ")"
	}
	// Somebody invited by handle and by email (l) accepts both at once: they get
	// the higher role of what still waits, unless the owner chose theirs.
	sql := `SELECT t.id, t.owner_id, CASE WHEN sp.state = '` + librarydomain.ShareInvited + `' AND sp.owner_set = 0
    AND (l.role = '` + librarydomain.RoleEdit + `' OR l.id IS NOT NULL AND NOT ` + runs("sp.ends_at") + `)
  THEN l.role ELSE sp.role END, sp.state, t.title, t.kind, sp.created_at, t.updated_at, sp.link_id
FROM ` + originals + `
LEFT JOIN share_links l ON l.id = sp.link_id AND l.sent_to_sealed <> '' AND l.used_at = 0 AND l.off_at = 0 AND l.deleted_at = 0 AND ` + runs("l.ends_at") + `
WHERE ` + b.opensFor(person) + ` AND (sp.state = '` + librarydomain.ShareIn + `'
  OR sp.state = '` + librarydomain.ShareInvited + `' AND (l.id IS NOT NULL OR ` + runs("sp.ends_at") + `))`
	if from != "" {
		sql += " AND sp.owner_id = " + b.arg(from)
	}
	return b.finish(sql + `
ORDER BY sp.created_at DESC, ` + b.byteOrder("t.id") + ` DESC
LIMIT ` + b.arg(limit)), b.args
}

// Facts about an original as the person has it.
const (
	// originalStarred is the person's own star.
	originalStarred = "COALESCE(k.starred_at, 0) > 0"
	// originalNeedsYou: a question is open, and the person may answer it.
	originalNeedsYou = "(sp.role = '" + librarydomain.RoleEdit + "' AND " + factAsked + ")"
	// originalUnread is lastWord (usecase/library) after the person's read mark.
	originalUnread = `(t.updated_at > COALESCE(k.read_at, 0) OR EXISTS (SELECT 1 FROM replies r WHERE r.thread_id = t.id
    AND (r.created_at > COALESCE(k.read_at, 0) OR r.agent_reply_at > COALESCE(k.read_at, 0))))`
)

// OriginalsFit reports whether a filter can keep somebody else's artifact.
// Computers, sessions, agents, and who else can see or read it are its owner's to know.
func OriginalsFit(f library.Filter) bool {
	if !f.Originals || f.MachineID != "" || f.SessionID != "" || f.Agent != "" {
		return false
	}
	for _, a := range f.Also {
		if a != librarydomain.AlsoApproved && a != librarydomain.AlsoArchived {
			return false
		}
	}
	return f.Who == "" || f.Who == librarydomain.WhoAll || f.Who == librarydomain.WhoShared
}

// originalFilter is the filter and search over originals as conditions.
func (b *sqlBuilder) originalFilter(f library.Filter) string {
	conds := []string{"1 = 1"}
	if f.NeedsYou {
		conds = append(conds, originalNeedsYou)
	}
	if f.Starred {
		conds = append(conds, originalStarred)
	}
	for _, a := range f.Also {
		switch a {
		case librarydomain.AlsoApproved:
			conds = append(conds, factApproved)
		case librarydomain.AlsoArchived:
			conds = append(conds, "t.status = '"+librarydomain.ThreadArchived+"'")
		}
	}
	for i, w := range f.Words {
		match := b.originalText(w)
		if i < len(f.SharedPlaces) && len(f.SharedPlaces[i].Agents) > 0 {
			match += " OR t.session_id IN (SELECT ss.id FROM agent_sessions ss WHERE ss.owner_id = t.owner_id AND ss.agent IN (" + b.list(f.SharedPlaces[i].Agents) + "))"
		}
		conds = append(conds, "("+match+")")
	}
	return strings.Join(conds, " AND ")
}

// originalText is textMatch for an artifact of any owner. The words of the
// person's originals are read: the indexes hold everybody's. One value with a
// limit, not an EXISTS, which PostgreSQL may answer by reading the parts of the
// whole server first.
func (b *sqlBuilder) originalText(word string) string {
	pieces := searchtext.Pieces(word)
	if len(pieces) == 0 {
		return "1 = 0"
	}
	return b.startIn("t.title_words", pieces) + " OR " + b.startIn("t.block_words", pieces) +
		" OR (SELECT 1 FROM search_parts p WHERE p.owner_id = t.owner_id AND p.thread_id = t.id AND " + b.startIn("p.words", pieces) + " LIMIT 1) = 1"
}

func (b *sqlBuilder) originalBase(person string, archived bool) string {
	w := b.opensFor(person) + letIn
	if !archived {
		w += " AND t.status <> '" + librarydomain.ThreadArchived + "'"
	}
	return w
}

// OriginalPageSQL reads the originals person sees after the cursor as library
// rows, newest change first.
func OriginalPageSQL(d Dialect, person string, q library.PageQuery) (string, []any) {
	b := &sqlBuilder{d: d}
	where := b.originalBase(person, q.Filter.Archived) + "\n  AND " + b.originalFilter(q.Filter)
	if q.After != nil {
		where += " AND (t.updated_at < " + b.arg(q.After.UpdatedAt) + " OR (t.updated_at = " + b.arg(q.After.UpdatedAt) +
			" AND " + b.byteOrder("t.id") + " < " + b.byteOrderArg(q.After.ID) + "))"
	}
	return b.finish(`SELECT t.id, t.owner_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.post_count, t.question_posts, t.open_questions,
  t.kind, t.summary, COALESCE(s.agent, ''), sp.role, COALESCE(pr.handle, ''), COALESCE(pr.name, ''),
  ` + boolean(originalStarred) + `, ` + boolean(originalNeedsYou) + `, ` + boolean(originalUnread) + `
FROM ` + originalsMarked + `
LEFT JOIN agent_sessions s ON s.id = t.session_id
LEFT JOIN share_profiles pr ON pr.owner_id = t.owner_id
WHERE ` + where + `
ORDER BY t.updated_at DESC, ` + b.byteOrder("t.id") + ` DESC
LIMIT ` + b.arg(q.Limit)), b.args
}

// OriginalCountSQL counts the originals person sees: all, those that need
// them, those they starred, and those the filter keeps in one number (see
// oneNeedsYou).
func OriginalCountSQL(d Dialect, person string, f library.Filter) (string, []any) {
	b := &sqlBuilder{d: d}
	kept := "0"
	if OriginalsFit(f) {
		kept = "CASE WHEN " + b.originalFilter(f) + " THEN CASE WHEN " + originalNeedsYou + " THEN " + oneNeedsYou + " + 1 ELSE 1 END ELSE 0 END"
	}
	return b.finish("SELECT COUNT(*), " + count(originalNeedsYou) + ", " + count(originalStarred) + ", CAST(COALESCE(SUM(" + kept + "), 0) AS BIGINT)\nFROM " + originalsMarked +
		"\nWHERE " + b.originalBase(person, f.Archived)), b.args
}

// SplitKept is how many rows a sum of kept rows holds, and how many of them
// need the person (see oneNeedsYou).
func SplitKept(sum int64) (matching, needsYou int) {
	return int(sum & (1<<32 - 1)), int(sum >> 32)
}

// OriginalAgentsSQL names the agents that made the originals person sees, for
// a search by an agent's name.
func OriginalAgentsSQL(d Dialect, person string) (string, []any) {
	b := &sqlBuilder{d: d}
	return b.finish("SELECT DISTINCT s.agent FROM " + originals + " JOIN agent_sessions s ON s.id = t.session_id\nWHERE " + b.opensFor(person) + letIn), b.args
}

// AgentOriginalsSQL is the same membership check for one open and the list.
// Filter closed rows before the limit. The member's session policy still
// decides whether a listed row is readable or needs permission.
func AgentOriginalsSQL(d Dialect, person, id string, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	return b.finish(b.agentOriginals(person, id, limit)), b.args
}

// AgentOriginalOrOwnSQL is AgentOriginalsSQL for one artifact, or that artifact
// as the session's own work: role "owner" and no handle.
func AgentOriginalOrOwnSQL(d Dialect, person, sessionID, id string) (string, []any) {
	b := &sqlBuilder{d: d}
	sql := "SELECT * FROM (" + b.agentOriginals(person, id, 1) + `) shared
UNION ALL SELECT id, owner_id, 'owner', '', title, kind, author, updated_at, 0 FROM threads
WHERE id = ` + b.arg(id) + " AND owner_id = " + b.arg(person) + " AND session_id = " + b.arg(sessionID)
	return b.finish(sql), b.args
}

func (b *sqlBuilder) agentOriginals(person, id string, limit int) string {
	sql := `SELECT t.id, t.owner_id, sp.role, pr.handle, t.title, t.kind, t.author, t.updated_at,
  CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
    ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END
FROM ` + originals + `
JOIN share_profiles pr ON pr.owner_id = t.owner_id AND pr.handle <> ''
WHERE ` + b.opensFor(person) + letIn + `
  AND sp.agents_off = 0 AND NOT t.unpublished
  AND NOT EXISTS (SELECT 1 FROM artifact_access a WHERE a.artifact_id = t.id AND
    ((a.owner_id = t.owner_id AND (a.hidden <> 0 OR a.rule = 'owner')) OR
     (a.owner_id = sp.person_id AND (a.hidden <> 0 OR a.rule NOT IN ('follow', 'agents')))))`
	if id != "" {
		sql += " AND t.id = " + b.arg(id)
	}
	return sql + " ORDER BY t.updated_at DESC, " + b.byteOrder("t.id") + " LIMIT " + b.arg(limit)
}
