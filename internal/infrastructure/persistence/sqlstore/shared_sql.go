package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The queries for what a person was sent. A person can hold several copies
// of one original, sent to their handle and to their email. Each keeps its
// own state; these queries show one row for them, and choose it before they
// count or limit.

func (b *sqlBuilder) json(col, key string) string {
	if b.d == Postgres {
		return "COALESCE(" + col + "::jsonb ->> '" + key + "', '')"
	}
	return "COALESCE(json_extract(" + col + ", '$." + key + "'), '')"
}

func (b *sqlBuilder) jsonInt(col, key string) string {
	if b.d == Postgres {
		return "COALESCE(CAST(NULLIF(" + col + "::jsonb ->> '" + key + "', '') AS BIGINT), 0)"
	}
	return "CAST(COALESCE(json_extract(" + col + ", '$." + key + "'), 0) AS BIGINT)"
}

// shown is the subquery "(…) shown": of the copies of one original that person
// sees, from one sender or from anyone (""), the id and state of the one to
// show. An accepted copy comes before a request, and of accepted copies the
// newest version. Then the first received wins, and then the lowest id: a
// request keeps its id whatever is sent or updated after it. A copy an admin
// took down, or whose sender is suspended, is not seen until that ends.
func (b *sqlBuilder) shown(person, from string) string {
	artifact := b.json("c.origin", "artifact_id")
	accepted := "r.state = '" + sharingdomain.ShareAccepted + "'"
	sql := `(SELECT x.id, x.state FROM (
  SELECT c.id, r.state, ROW_NUMBER() OVER (
    PARTITION BY c.owner_id, c.key_id, ` + b.json("c.origin", "source") + `, ` + artifact + `, CASE WHEN ` + artifact + ` = '' THEN c.id ELSE '' END
    ORDER BY ` + boolean(accepted) + ` DESC, CASE WHEN ` + accepted + ` THEN ` + b.jsonInt("c.origin", "version") + ` ELSE 0 END DESC,
      r.created_at, ` + b.byteOrder("c.id") + `) AS place
  FROM copy_recipients r JOIN copies c ON c.id = r.copy_id
  WHERE r.person_id = ` + b.arg(person) + ` AND c.removed_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM reports d WHERE d.path = '/s/' || c.slug AND d.status IN ('disabled', 'countered', 'upheld'))
    AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = c.owner_id AND a.suspended_at IS NOT NULL)
    AND r.state IN ('` + sharingdomain.ShareRequest + `', '` + sharingdomain.ShareAccepted + `')`
	if from != "" {
		sql += " AND c.owner_id = " + b.arg(from)
	}
	return sql + ") x WHERE x.place = 1) shown"
}

// SharedInboxSQL is one page of the requests and accepted copies person
// sees, last received first.
func SharedInboxSQL(d Dialect, person, from string, after *sharing.SharedCursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	sql := `SELECT c.id, c.owner_id, c.slug, c.audience, c.content, c.origin, c.sent_by, c.key_id, c.created_at, c.updated_at,
  r.state, r.prev_state, r.opened_at, r.delivered, r.created_at, r.updated_at
FROM ` + b.shown(person, from) + ` JOIN copies c ON c.id = shown.id JOIN copy_recipients r ON r.copy_id = c.id
WHERE r.person_id = ` + b.arg(person)
	if after != nil {
		at := kernel.Millis(after.ReceivedAt)
		sql += " AND (r.created_at < " + b.arg(at) + " OR (r.created_at = " + b.arg(at) +
			" AND " + b.byteOrder("c.id") + " < " + b.byteOrderArg(after.ID) + "))"
	}
	sql += `
ORDER BY r.created_at DESC, ` + b.byteOrder("c.id") + ` DESC
LIMIT ` + b.arg(limit)
	return b.finish(sql), b.args
}

// SharedCountSQL counts the accepted copies person sees, for the library's
// Shared with you counts.
func SharedCountSQL(d Dialect, person string) (string, []any) {
	b := &sqlBuilder{d: d}
	return b.finish("SELECT COUNT(*) FROM " + b.shown(person, "") + " WHERE shown.state = '" + sharingdomain.ShareAccepted + "'"), b.args
}

// SharedPageSQL is the query for accepted copies as library rows: only the
// fields the row uses, with the copy's content JSON extracted by the engine
// so the whole content never crosses into Go. It chooses the page's copies
// first and reads the content of those only: a content can be large, and a
// person can have thousands of copies.
func SharedPageSQL(d Dialect, owner string, after *library.Cursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	order := `
ORDER BY c.updated_at DESC, ` + b.byteOrder("c.id") + " DESC"
	page := "SELECT c.id FROM " + b.shown(owner, "") + ` JOIN copies c ON c.id = shown.id
WHERE shown.state = '` + sharingdomain.ShareAccepted + `'`
	if after != nil {
		page += " AND (c.updated_at < " + b.arg(after.UpdatedAt) + " OR (c.updated_at = " + b.arg(after.UpdatedAt) +
			" AND " + b.byteOrder("c.id") + " < " + b.byteOrderArg(after.ID) + "))"
	}
	page += order + " LIMIT " + b.arg(limit)
	sql := `SELECT c.id, c.slug, ` + b.json("c.content", "title") + `, ` + b.json("c.content", "kind") + `, ` +
		b.jsonInt("c.content", "version") + `, c.created_at, c.updated_at
FROM (` + page + `) page JOIN copies c ON c.id = page.id` + order
	return b.finish(sql), b.args
}
